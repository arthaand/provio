"use client";
import { useAuth } from '@/features/insight/auth-context';
import React, { useState, useEffect } from 'react';
import Topbar from '@/features/insight/components/Topbar';

export default function RiskSLAPage() {
  const { authFetch } = useAuth();
  const [data, setData] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [search, setSearch] = useState("");
  const [sortConfig, setSortConfig] = useState({ key: 'late_rate', direction: 'desc' });
  const [currentPage, setCurrentPage] = useState(1);
  const [itemsPerPage] = useState(10);

  useEffect(() => {
    // Check sessionStorage cache first
    const cachedData = sessionStorage.getItem('provio_riskguard_sla_cache');
    let hasCache = false;
    if (cachedData) {
      try {
        setData(JSON.parse(cachedData) || []);
        setLoading(false); // Instantly loaded!
        hasCache = true;
      } catch (e: any) {
        console.error('Failed to parse cached RiskGuard SLA:', e);
      }
    }

    authFetch('/api/v1/insight/riskguard/sla')
      .then(res => res.json())
      .then(json => {
        const freshData = Array.isArray(json) ? json : [];
        setData(freshData);
        try {
          sessionStorage.setItem('provio_riskguard_sla_cache', JSON.stringify(freshData));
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
    const headers = ["SKU", "Nama Produk", "Total Pesanan", "Late Orders", "Late Rate %", "Status"];
    const csvContent = [
      headers.join(","),
      ...filtered.map(item => [
        `"${item.sku_induk}"`,
        `"${item.nama_produk}"`,
        item.total_order,
        item.late_orders,
        item.late_rate.toFixed(2),
        item.sla_status
      ].join(","))
    ].join("\n");

    const blob = new Blob([csvContent], { type: 'text/csv;charset=utf-8;' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.setAttribute("download", "risk_sla_alerts.csv");
    document.body.appendChild(link);
    link.click();
    document.body.removeChild(link);
    URL.revokeObjectURL(url);
  };

  const sortedData = [...data].sort((a, b) => {
    if (a[sortConfig.key] < b[sortConfig.key]) return sortConfig.direction === 'asc' ? -1 : 1;
    if (a[sortConfig.key] > b[sortConfig.key]) return sortConfig.direction === 'asc' ? 1 : -1;
    return 0;
  });

  const filtered = sortedData.filter(d =>
    d.nama_produk.toLowerCase().includes(search.toLowerCase()) ||
    d.sku_induk.toLowerCase().includes(search.toLowerCase())
  );

  const indexOfLastItem = currentPage * itemsPerPage;
  const indexOfFirstItem = indexOfLastItem - itemsPerPage;
  const currentItems = filtered.slice(indexOfFirstItem, indexOfLastItem);
  const totalPages = Math.ceil(filtered.length / itemsPerPage);

  if (loading) return (
    <div style={{ display: 'flex', height: '80vh', alignItems: 'center', justifyContent: 'center' }}>
      <p style={{ color: '#64748b', fontWeight: '600', letterSpacing: '0.1em' }}>SCANNING SLA COMPLIANCE...</p>
    </div>
  );

  return (
    <>
      <Topbar title="Peringatan SLA" subtitle="Produk dengan keterlambatan pengiriman kritis, untuk mencegah penalti marketplace.">
        <button type="button" onClick={downloadCSV} className="pv-topbar-btn">
          Ekspor CSV
        </button>
      </Topbar>
      <div className="db-content">
      <div className="premium-card" style={{ padding: '32px' }}>
        <div style={{ marginBottom: '32px' }}>
          <input
            type="text"
            placeholder="Search SKU or products..."
            className="premium-input"
            value={search}
            onChange={(e) => { setSearch(e.target.value); setCurrentPage(1); }}
          />
        </div>

        <div style={{ overflowX: 'auto' }}>
          <table className="premium-table">
            <thead>
              <tr>
                <th onClick={() => handleSort('nama_produk')} style={{ cursor: 'pointer' }}>
                  Product {sortConfig.key === 'nama_produk' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}
                </th>
                <th onClick={() => handleSort('total_order')} style={{ textAlign: 'center', cursor: 'pointer' }}>
                  Total Orders {sortConfig.key === 'total_order' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}
                </th>
                <th onClick={() => handleSort('late_orders')} style={{ textAlign: 'center', cursor: 'pointer' }}>
                  Late Orders {sortConfig.key === 'late_orders' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}
                </th>
                <th onClick={() => handleSort('late_rate')} style={{ textAlign: 'center', cursor: 'pointer' }}>
                  Late Rate (%) {sortConfig.key === 'late_rate' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}
                </th>
                <th onClick={() => handleSort('sla_status')} style={{ textAlign: 'center', cursor: 'pointer' }}>
                  Status {sortConfig.key === 'sla_status' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}
                </th>
              </tr>
            </thead>
            <tbody>
              {currentItems.map((item, i) => (
                <tr key={i}>
                  <td>
                    <div style={{ fontWeight: '700', color: '#1e293b' }}>{item.nama_produk}</div>
                    <div style={{ fontSize: '11px', color: '#94a3b8', fontWeight: '600' }}>{item.sku_induk}</div>
                  </td>
                  <td style={{ textAlign: 'center', color: '#475569' }}>{item.total_order}</td>
                  <td style={{ textAlign: 'center', color: '#e11d48', fontWeight: '600' }}>{item.late_orders}</td>
                  <td style={{ textAlign: 'center', fontWeight: '900', color: '#e11d48' }}>{item.late_rate.toFixed(1)}%</td>
                  <td style={{ textAlign: 'center', whiteSpace: 'nowrap' }}>
                    <span style={{
                      padding: '6px 12px',
                      borderRadius: '8px',
                      fontSize: '11px',
                      fontWeight: '800',
                      whiteSpace: 'nowrap',
                      display: 'inline-block',
                      background: item.sla_status.includes('🚨') ? '#fef2f2' : (item.sla_status.includes('⚠️') ? '#fffbeb' : '#f0fdf4'),
                      color: item.sla_status.includes('🚨') ? '#991b1b' : (item.sla_status.includes('⚠️') ? '#92400e' : '#166534'),
                    }}>
                      {item.sla_status}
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
        .premium-input:focus { border-color: #f59e0b; background: white; box-shadow: 0 0 0 4px rgb(245 158 11 / 0.1); }
        .download-btn { padding: 12px 24px; background: #0f172a; color: white; border: none; border-radius: 12px; font-weight: 700; cursor: pointer; transition: all 0.2s; }
        .download-btn:hover { background: #1e293b; transform: translateY(-2px); box-shadow: 0 4px 12px rgb(0 0 0 / 0.1); }
        .premium-table { width: 100%; border-collapse: separate; border-spacing: 0 8px; }
        .premium-table th { padding: 12px 16px; color: #94a3b8; font-size: 11px; font-weight: 800; text-transform: uppercase; letter-spacing: 0.1em; }
        .premium-table td { padding: 16px; background: #fcfdfe; border-top: 1px solid #f1f5f9; border-bottom: 1px solid #f1f5f9; font-size: 14px; }
        .premium-table tr td:first-child { border-left: 1px solid #f1f5f9; border-top-left-radius: 12px; border-bottom-left-radius: 12px; }
        .premium-table tr td:last-child { border-right: 1px solid #f1f5f9; border-top-right-radius: 12px; border-bottom-right-radius: 12px; }
        .page-btn { padding: 8px 14px; border-radius: 10px; border: 1px solid #e2e8f0; background: white; color: #475569; font-weight: 700; font-size: 13px; cursor: pointer; transition: all 0.2s; }
        .page-btn.active { background: #f59e0b; color: white; border-color: #f59e0b; }
        .page-btn:disabled { opacity: 0.5; cursor: not-allowed; }
      `}</style>
      </div>
    </>
  );
}
