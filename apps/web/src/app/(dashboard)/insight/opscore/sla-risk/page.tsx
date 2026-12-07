"use client";
import { useAuth } from '@/features/insight/auth-context';
import React, { useState, useEffect } from 'react';
import Topbar from '@/features/insight/components/Topbar';

export default function SLARiskPage() {
  const { authFetch } = useAuth();
  const [data, setData] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [searchTerm, setSearchTerm] = useState('');
  const [currentPage, setCurrentPage] = useState(1);
  const [isExporting, setIsExporting] = useState(false);
  const [sortConfig, setSortConfig] = useState({ key: 'late_rate', direction: 'desc' });
  const itemsPerPage = 10;

  useEffect(() => {
    const fetchData = async () => {
      try {
        const res = await authFetch('/api/v1/insight/opscore/sla-risk');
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
      const headers = ["SKU Induk", "Nama Produk", "Total Order", "Late Orders", "Late Rate (%)", "Status"];
      const rows = data.map(item => [
        item.sku_induk,
        item.nama_produk,
        item.total_order,
        item.late_orders,
        item.late_rate.toFixed(2),
        item.sla_status
      ]);

      const csvContent = "data:text/csv;charset=utf-8,"
        + headers.join(",") + "\n"
        + rows.map(e => e.join(",")).join("\n");

      const encodedUri = encodeURI(csvContent);
      const link = document.createElement("a");
      link.setAttribute("href", encodedUri);
      link.setAttribute("download", "sla_risk_report.csv");
      document.body.appendChild(link);
      link.click();
      document.body.removeChild(link);
      setIsExporting(false);
    }, 800);
  };

  // Filter & Sort
  const filteredData = data.filter(item =>
    item.nama_produk.toLowerCase().includes(searchTerm.toLowerCase()) ||
    item.sku_induk.toLowerCase().includes(searchTerm.toLowerCase())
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
      <Topbar title="Peringatan Risiko SLA 🚨" subtitle="Deteksi produk yang sering telat kirim dan beresiko penalti." />
      <div style={{ padding: '24px' }}>

        <div className="chart-card" style={{ padding: '0', overflow: 'hidden' }}>
          <div style={{ padding: '20px', borderBottom: '1px solid #f1f5f9', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <div style={{ display: 'flex', gap: '12px', alignItems: 'center' }}>
              <input
                type="text"
                placeholder="Cari SKU atau Nama Produk..."
                value={searchTerm}
                onChange={(e) => { setSearchTerm(e.target.value); setCurrentPage(1); }}
                style={{ padding: '10px 16px', borderRadius: '10px', border: '1px solid #e2e8f0', width: '300px', fontSize: '14px' }}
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
                onMouseEnter={(e) => {
                  if (!isExporting) {
                    e.currentTarget.style.borderColor = '#2563eb';
                    e.currentTarget.style.color = '#2563eb';
                    e.currentTarget.style.background = '#f8fafc';
                  }
                }}
                onMouseLeave={(e) => {
                  if (!isExporting) {
                    e.currentTarget.style.borderColor = '#e2e8f0';
                    e.currentTarget.style.color = '#64748b';
                    e.currentTarget.style.background = 'transparent';
                  }
                }}
              >
                {isExporting ? (
                  <>
                    <svg className="animate-spin" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round" style={{ animation: 'spin 1s linear infinite' }}>
                      <path d="M21 12a9 9 0 1 1-6.219-8.56"></path>
                    </svg>
                    <span>Menyimpan...</span>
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
            <div style={{ fontSize: '13px', color: '#64748b' }}>
              Menampilkan {currentItems.length} dari {filteredData.length} Produk
            </div>
          </div>

          <div style={{ overflowX: 'auto' }}>
            <table className="sku-table">
              <thead>
                <tr>
                  <th onClick={() => handleSort('nama_produk')} style={{ cursor: 'pointer' }}>
                    Produk {sortConfig.key === 'nama_produk' && (sortConfig.direction === 'asc' ? '↑' : '↓')}
                  </th>
                  <th onClick={() => handleSort('total_order')} style={{ textAlign: 'center', cursor: 'pointer' }}>
                    Total Pesanan {sortConfig.key === 'total_order' && (sortConfig.direction === 'asc' ? '↑' : '↓')}
                  </th>
                  <th onClick={() => handleSort('late_orders')} style={{ textAlign: 'center', cursor: 'pointer' }}>
                    Jumlah Keterlambatan {sortConfig.key === 'late_orders' && (sortConfig.direction === 'asc' ? '↑' : '↓')}
                  </th>
                  <th onClick={() => handleSort('late_rate')} style={{ textAlign: 'center', cursor: 'pointer' }}>
                    Tingkat Keterlambatan (%) {sortConfig.key === 'late_rate' && (sortConfig.direction === 'asc' ? '↑' : '↓')}
                  </th>
                  <th onClick={() => handleSort('sla_status')} style={{ textAlign: 'center', cursor: 'pointer', width: '150px' }}>
                    Status {sortConfig.key === 'sla_status' && (sortConfig.direction === 'asc' ? '↑' : '↓')}
                  </th>
                </tr>
              </thead>
              <tbody>
                {loading ? (
                  <tr><td colSpan={5} style={{ textAlign: 'center', padding: '40px' }}>Memuat data SLA...</td></tr>
                ) : currentItems.length === 0 ? (
                  <tr><td colSpan={5} style={{ textAlign: 'center', padding: '40px' }}>Data tidak ditemukan.</td></tr>
                ) : (
                  currentItems.map((item, i) => (
                    <tr key={i}>
                      <td>
                        <div style={{ fontWeight: '700', color: '#1e293b' }}>{item.nama_produk}</div>
                        <div style={{ fontSize: '11px', color: '#64748b' }}>SKU: {item.sku_induk}</div>
                      </td>
                      <td style={{ textAlign: 'center', fontWeight: '600' }}>{item.total_order}</td>
                      <td style={{ textAlign: 'center', color: '#ef4444', fontWeight: '700' }}>{item.late_orders}</td>
                      <td style={{ textAlign: 'center' }}>
                        <div style={{ display: 'flex', alignItems: 'center', gap: '8px', justifyContent: 'center' }}>
                          <div style={{ width: '60px', height: '6px', background: '#f1f5f9', borderRadius: '3px', overflow: 'hidden' }}>
                            <div style={{ width: `${Math.min(item.late_rate, 100)}%`, height: '100%', background: item.late_rate > 20 ? '#ef4444' : item.late_rate > 10 ? '#f59e0b' : '#10b981' }}></div>
                          </div>
                          <span style={{ fontWeight: '700', minWidth: '40px' }}>{item.late_rate.toFixed(1)}%</span>
                        </div>
                      </td>
                      <td style={{ textAlign: 'center' }}>
                        <span style={{
                          padding: '4px 12px',
                          borderRadius: '20px',
                          fontSize: '11px',
                          fontWeight: '700',
                          background: item.sla_status.includes('🚨') ? '#fee2e2' : item.sla_status.includes('⚠️') ? '#fef3c7' : '#ecfdf5',
                          color: item.sla_status.includes('🚨') ? '#ef4444' : item.sla_status.includes('⚠️') ? '#d97706' : '#10b981',
                          border: '1px solid currentColor'
                        }}>
                          {item.sla_status}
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
            <div style={{ padding: '16px 20px', borderTop: '1px solid #f1f5f9', display: 'flex', justifyContent: 'space-between', alignItems: 'center', background: '#f8fafc' }}>
              <div style={{ fontSize: '12px', color: '#64748b' }}>
                Halaman <b>{currentPage}</b> dari <b>{totalPages}</b>
              </div>
              <div style={{ display: 'flex', gap: '8px' }}>
                <button
                  disabled={currentPage === 1}
                  onClick={() => setCurrentPage(prev => prev - 1)}
                  style={{ padding: '6px 12px', borderRadius: '8px', border: '1px solid #e2e8f0', background: currentPage === 1 ? '#f1f5f9' : 'white', cursor: currentPage === 1 ? 'not-allowed' : 'pointer', fontSize: '12px' }}
                >
                  Previous
                </button>
                <button
                  disabled={currentPage >= totalPages}
                  onClick={() => setCurrentPage(prev => prev + 1)}
                  style={{ padding: '6px 12px', borderRadius: '8px', border: '1px solid #e2e8f0', background: currentPage >= totalPages ? '#f1f5f9' : 'white', cursor: currentPage >= totalPages ? 'not-allowed' : 'pointer', fontSize: '12px' }}
                >
                  Next
                </button>
              </div>
            </div>
          )}
        </div>
        <style jsx>{`
        @keyframes spin {
          from { transform: rotate(0deg); }
          to { transform: rotate(360deg); }
        }
      `}</style>
      </div>
    </>
  );
}
