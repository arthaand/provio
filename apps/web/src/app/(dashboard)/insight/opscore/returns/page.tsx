"use client";
import { useAuth } from '@/features/insight/auth-context';
import React, { useState, useEffect } from 'react';
import Topbar from '@/features/insight/components/Topbar';

export default function ReturnRatePage() {
  const { authFetch } = useAuth();
  const [data, setData] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [searchTerm, setSearchTerm] = useState('');
  const [currentPage, setCurrentPage] = useState(1);
  const [sortConfig, setSortConfig] = useState({ key: 'return_rate', direction: 'desc' });
  const [isExporting, setIsExporting] = useState(false);
  const itemsPerPage = 10;

  useEffect(() => {
    const fetchData = async () => {
      try {
        const res = await authFetch('/api/v1/insight/opscore/returns');
        const json = await res.json();
        setData(Array.isArray(json) ? json : []);
      } catch (err: any) {
        console.error(err);
      } finally {
        setLoading(false);
      }
    };
    fetchData();
  }, []);

  const handleSort = (key: any) => {
    let direction = 'asc';
    if (sortConfig.key === key && sortConfig.direction === 'asc') {
      direction = 'desc';
    }
    setSortConfig({ key, direction });
    setCurrentPage(1);
  };

  const downloadCSV = () => {
    if (!data.length) return;
    setIsExporting(true);
    setTimeout(() => {
      const headers = ["Kota", "Total Qty", "Total Return", "Rasio Retur (%)", "Status"];
      const rows = data.map(item => [
        item.kota,
        item.total_qty,
        item.total_return,
        item.return_rate.toFixed(2),
        item.status
      ]);

      const csvContent = "data:text/csv;charset=utf-8,"
        + headers.join(",") + "\n"
        + rows.map(e => e.join(",")).join("\n");

      const encodedUri = encodeURI(csvContent);
      const link = document.createElement("a");
      link.setAttribute("href", encodedUri);
      link.setAttribute("download", "return_rate_report.csv");
      document.body.appendChild(link);
      link.click();
      document.body.removeChild(link);
      setIsExporting(false);
    }, 800);
  };

  // Filter & Sort
  const filteredData = data.filter(item =>
    item.kota.toLowerCase().includes(searchTerm.toLowerCase())
  );

  const sortedData = [...filteredData].sort((a, b) => {
    if (a[sortConfig.key] < b[sortConfig.key]) return sortConfig.direction === 'asc' ? -1 : 1;
    if (a[sortConfig.key] > b[sortConfig.key]) return sortConfig.direction === 'asc' ? 1 : -1;
    return 0;
  });

  // Pagination
  const totalPages = Math.ceil(sortedData.length / itemsPerPage);
  const currentItems = sortedData.slice((currentPage - 1) * itemsPerPage, currentPage * itemsPerPage);

  return (
    <>
      <Topbar title="Return Rate per Kota 📦↩️" subtitle="Analisa pengembalian barang berdasarkan wilayah geografis." />
      <div style={{ padding: '24px' }}>
        <div style={{ display: 'grid', gridTemplateColumns: '1fr 2fr', gap: '24px' }}>
          {/* Summary Card */}
          <div style={{ display: 'flex', flexDirection: 'column', gap: '24px' }}>
            <div className="chart-card" style={{ padding: '24px', background: '#1e293b', color: 'white' }}>
              <div style={{ fontSize: '14px', opacity: 0.8, marginBottom: '8px' }}>Kota High Risk Terdeteksi</div>
              <div style={{ fontSize: '32px', fontWeight: '800' }}>{data.filter(d => d.status.includes('🚨')).length}</div>
              <div style={{ fontSize: '12px', marginTop: '16px', padding: '8px', background: 'rgba(255,255,255,0.1)', borderRadius: '8px' }}>
                Wilayah dengan rasio retur di atas 20% memerlukan perhatian khusus pada kurir atau kualitas packing.
              </div>
            </div>

            <div className="chart-card" style={{ padding: '24px' }}>
              <div className="chart-card-title" style={{ marginBottom: '16px', fontSize: '14px' }}>Top 5 Kota dengan Retur Tertinggi</div>
              <div style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
                {[...data].sort((a, b) => b.return_rate - a.return_rate).slice(0, 5).map((item, i) => (
                  <div key={i} style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                    <span style={{ fontSize: '13px', fontWeight: '600' }}>{item.kota}</span>
                    <span style={{ fontSize: '13px', fontWeight: '800', color: '#ef4444' }}>{item.return_rate.toFixed(1)}%</span>
                  </div>
                ))}
              </div>
            </div>
          </div>

          {/* Table Card */}
          <div className="chart-card" style={{ padding: '0', overflow: 'hidden', display: 'flex', flexDirection: 'column' }}>
            <div style={{ padding: '20px', borderBottom: '1px solid #f1f5f9', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <div style={{ display: 'flex', gap: '12px', alignItems: 'center' }}>
                <input
                  type="text"
                  placeholder="Cari Kota..."
                  value={searchTerm}
                  onChange={(e) => { setSearchTerm(e.target.value); setCurrentPage(1); }}
                  style={{ padding: '10px 16px', borderRadius: '10px', border: '1px solid #e2e8f0', width: '250px', fontSize: '14px' }}
                />
                <button
                  onClick={downloadCSV}
                  disabled={isExporting}
                  style={{
                    padding: '8px 16px',
                    fontSize: '13px',
                    background: isExporting ? '#f1f5f9' : 'transparent',
                    color: isExporting ? '#94a3b8' : '#64748b',
                    border: '1px solid #e2e8f0',
                    borderRadius: '10px',
                    fontWeight: '600',
                    cursor: isExporting ? 'not-allowed' : 'pointer',
                    display: 'flex',
                    alignItems: 'center',
                    gap: '8px',
                    transition: 'all 0.2s ease',
                    height: '42px'
                  }}
                  onMouseEnter={(e) => { if (!isExporting) { e.currentTarget.style.borderColor = '#2563eb'; e.currentTarget.style.color = '#2563eb'; } }}
                  onMouseLeave={(e) => { if (!isExporting) { e.currentTarget.style.borderColor = '#e2e8f0'; e.currentTarget.style.color = '#64748b'; } }}
                >
                  {isExporting ? (
                    <>
                      <svg className="animate-spin" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round" style={{ animation: 'spin 1s linear infinite' }}>
                        <path d="M21 12a9 9 0 1 1-6.219-8.56"></path>
                      </svg>
                      <span>...</span>
                    </>
                  ) : (
                    <>
                      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
                        <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"></path>
                        <polyline points="7 10 12 15 17 10"></polyline>
                        <line x1="12" y1="15" x2="12" y2="3"></line>
                      </svg>
                      <span>Export CSV</span>
                    </>
                  )}
                </button>
              </div>
              <div style={{ fontSize: '12px', color: '#64748b' }}>
                Halaman {currentPage} dari {totalPages || 1}
              </div>
            </div>

            <div style={{ flex: 1, overflowX: 'auto' }}>
              <table className="stack-table sku-table">
                <thead>
                  <tr>
                    <th onClick={() => handleSort('kota')} style={{ cursor: 'pointer' }}>
                      Kota {sortConfig.key === 'kota' && (sortConfig.direction === 'asc' ? '↑' : '↓')}
                    </th>
                    <th onClick={() => handleSort('total_qty')} style={{ textAlign: 'center', cursor: 'pointer' }}>
                      Total Qty {sortConfig.key === 'total_qty' && (sortConfig.direction === 'asc' ? '↑' : '↓')}
                    </th>
                    <th onClick={() => handleSort('total_return')} style={{ textAlign: 'center', cursor: 'pointer' }}>
                      Total Retur {sortConfig.key === 'total_return' && (sortConfig.direction === 'asc' ? '↑' : '↓')}
                    </th>
                    <th onClick={() => handleSort('return_rate')} style={{ textAlign: 'center', cursor: 'pointer' }}>
                      Rasio Retur{sortConfig.key === 'return_rate' && (sortConfig.direction === 'asc' ? '↑' : '↓')}
                    </th>
                    <th onClick={() => handleSort('status')} style={{ textAlign: 'center', cursor: 'pointer' }}>
                      Risk Status {sortConfig.key === 'status' && (sortConfig.direction === 'asc' ? '↑' : '↓')}
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {loading ? (
                    <tr><td colSpan={5} style={{ textAlign: 'center', padding: '40px' }}>Memuat data wilayah...</td></tr>
                  ) : currentItems.length === 0 ? (
                    <tr><td colSpan={5} style={{ textAlign: 'center', padding: '40px' }}>Data tidak ditemukan.</td></tr>
                  ) : (
                    currentItems.map((item, i) => (
                      <tr key={i}>
                        <td style={{ fontWeight: '700' }}>{item.kota}</td>
                        <td style={{ textAlign: 'center' }}>{item.total_qty}</td>
                        <td style={{ textAlign: 'center', color: '#ef4444', fontWeight: '600' }}>{item.total_return}</td>
                        <td style={{ textAlign: 'center' }}>
                          <span style={{ fontWeight: '800', color: item.return_rate > 15 ? '#ef4444' : '#1e293b' }}>
                            {item.return_rate.toFixed(1)}%
                          </span>
                        </td>
                        <td style={{ textAlign: 'center' }}>
                          <span style={{
                            padding: '4px 10px',
                            borderRadius: '6px',
                            fontSize: '11px',
                            fontWeight: '700',
                            background: item.status.includes('🚨') ? '#fee2e2' : item.status.includes('⚠️') ? '#fef3c7' : '#ecfdf5',
                            color: item.status.includes('🚨') ? '#ef4444' : item.status.includes('⚠️') ? '#d97706' : '#10b981',
                          }}>
                            {item.status}
                          </span>
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>

            {/* Pagination Footer */}
            {totalPages > 1 && (
              <div style={{ padding: '16px 20px', borderTop: '1px solid #f1f5f9', display: 'flex', justifyContent: 'center', alignItems: 'center', gap: '12px', background: '#f8fafc' }}>
                <button
                  disabled={currentPage === 1}
                  onClick={() => setCurrentPage(prev => prev - 1)}
                  style={{ padding: '6px 16px', borderRadius: '8px', border: '1px solid #e2e8f0', background: currentPage === 1 ? '#f1f5f9' : 'white', cursor: currentPage === 1 ? 'not-allowed' : 'pointer', fontSize: '13px' }}
                >
                  Previous
                </button>
                <button
                  disabled={currentPage >= totalPages}
                  onClick={() => setCurrentPage(prev => prev + 1)}
                  style={{ padding: '6px 16px', borderRadius: '8px', border: '1px solid #e2e8f0', background: currentPage >= totalPages ? '#f1f5f9' : 'white', cursor: currentPage >= totalPages ? 'not-allowed' : 'pointer', fontSize: '13px' }}
                >
                  Next
                </button>
              </div>
            )}
          </div>
        </div>
      </div>
      <style jsx>{`
        @keyframes spin {
          from { transform: rotate(0deg); }
          to { transform: rotate(360deg); }
        }
      `}</style>
    </>
  );
}
