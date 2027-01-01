"use client";
import React, { useState, useEffect } from 'react';
import { useAuth } from '@/features/insight/auth-context';
import Topbar from '@/features/insight/components/Topbar';

export default function RiskReturnsPage() {
  const { authFetch } = useAuth();
  const [data, setData] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [search, setSearch] = useState("");
  const [sortConfig, setSortConfig] = useState({ key: 'refund_value', direction: 'desc' });
  const [currentPage, setCurrentPage] = useState(1);
  const [itemsPerPage] = useState(10);
  const [isExporting, setIsExporting] = useState(false);

  // SKU Detail State
  const [selectedProduct, setSelectedProduct] = useState<any>(null);
  const [skuDetails, setSkuDetails] = useState<any[]>([]);
  const [skuLoading, setSkuLoading] = useState(false);

  useEffect(() => {
    // Check sessionStorage cache first
    const cachedData = sessionStorage.getItem('provio_riskguard_returns_cache');
    let hasCache = false;
    if (cachedData) {
      try {
        setData(JSON.parse(cachedData) || []);
        setLoading(false); // Instantly loaded!
        hasCache = true;
      } catch (e: any) {
        console.error('Failed to parse cached RiskGuard returns data:', e);
      }
    }

    authFetch('/api/v1/insight/riskguard/returns')
      .then(res => res.json())
      .then(json => {
        const freshData = Array.isArray(json) ? json : [];
        setData(freshData);
        try {
          sessionStorage.setItem('provio_riskguard_returns_cache', JSON.stringify(freshData));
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

  const fetchSkuDetails = async (productName: any) => {
    if (selectedProduct === productName) {
      setSelectedProduct(null);
      return;
    }
    
    console.log("Fetching SKU details for:", productName);
    setSkuLoading(true);
    setSelectedProduct(productName);
    setSkuDetails([]); // Clear previous
    try {
      const res = await authFetch(`/api/v1/insight/riskguard/returns/sku?product_name=${encodeURIComponent(productName)}`);
      const json = await res.json();
      if (!res.ok) throw new Error(json.error || "Failed to fetch");
      setSkuDetails(Array.isArray(json) ? json : []);
    } catch (err: any) {
      console.error("Failed to fetch SKU details", err);
      setSkuDetails([]);
    } finally {
      setSkuLoading(false);
    }
  };

  const downloadCSV = () => {
    if (!filtered.length) return;
    setIsExporting(true);
    setTimeout(() => {
      const headers = ["Nama Produk", "Terjual", "Refund Qty", "Refund Value", "Refund Rate %"];
      const csvContent = [
        headers.join(","),
        ...filtered.map(item => [
          `"${item.nama_produk}"`,
          item.total_terjual,
          item.total_refund,
          item.refund_value,
          item.refund_rate_pct
        ].join(","))
      ].join("\n");

      const blob = new Blob([csvContent], { type: 'text/csv;charset=utf-8;' });
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.setAttribute("download", `risk_returns_${new Date().toISOString().split('T')[0]}.csv`);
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
    d.nama_produk.toLowerCase().includes(search.toLowerCase())
  );

  const indexOfLastItem = currentPage * itemsPerPage;
  const indexOfFirstItem = indexOfLastItem - itemsPerPage;
  const currentItems = filtered.slice(indexOfFirstItem, indexOfLastItem);
  const totalPages = Math.ceil(filtered.length / itemsPerPage);

  if (loading) return (
    <div style={{ display: 'flex', height: '80vh', alignItems: 'center', justifyContent: 'center' }}>
      <p style={{ color: '#6366f1', fontWeight: '800', letterSpacing: '0.15em' }}>ANALYZING PRODUCT RETURNS...</p>
    </div>
  );

  return (
    <>
      <Topbar
        title="Product Return Risk"
        subtitle="Identify products causing significant financial leakage due to high refund rates."
      />
      <div style={{ padding: '24px', background: '#f8fafc', minHeight: '100vh' }}>
        <div className="premium-card" style={{ padding: '32px' }}>
          <div style={{ marginBottom: '32px', display: 'flex', gap: '12px', alignItems: 'center' }}>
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
                    <line x1="12" y1="15" x2="12" y2="3" />
                  </svg>
                  Export CSV
                </>
              )}
            </button>
          </div>

          <div style={{ overflowX: 'auto' }}>
            <table className="stack-table premium-table">
              <thead>
                <tr>
                  <th onClick={() => handleSort('nama_produk')} style={{ cursor: 'pointer' }}>
                    Product Name {sortConfig.key === 'nama_produk' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}
                  </th>
                  <th onClick={() => handleSort('total_terjual')} style={{ textAlign: 'center', cursor: 'pointer' }}>
                    Sold Qty {sortConfig.key === 'total_terjual' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}
                  </th>
                  <th onClick={() => handleSort('total_refund')} style={{ textAlign: 'center', cursor: 'pointer' }}>
                    Refund Qty {sortConfig.key === 'total_refund' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}
                  </th>
                  <th onClick={() => handleSort('refund_value')} style={{ textAlign: 'right', cursor: 'pointer' }}>
                    Refund Value {sortConfig.key === 'refund_value' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}
                  </th>
                  <th onClick={() => handleSort('refund_rate_pct')} style={{ textAlign: 'center', cursor: 'pointer' }}>
                    Rasio Retur % {sortConfig.key === 'refund_rate_pct' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}
                  </th>
                </tr>
              </thead>
              <tbody>
                {currentItems.map((item, i) => (
                  <React.Fragment key={i}>
                    <tr 
                      onClick={() => fetchSkuDetails(item.nama_produk)} 
                      style={{ cursor: 'pointer' }}
                      className={selectedProduct === item.nama_produk ? 'active-row' : ''}
                    >
                      <td style={{ fontWeight: '700', color: '#1e293b' }}>
                        <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                          <span style={{ 
                            fontSize: '10px', 
                            transition: 'transform 0.2s',
                            transform: selectedProduct === item.nama_produk ? 'rotate(90deg)' : 'rotate(0deg)',
                            color: '#6366f1'
                          }}>▶</span>
                          {item.nama_produk}
                        </div>
                      </td>
                      <td style={{ textAlign: 'center', color: '#475569' }}>{item.total_terjual}</td>
                      <td style={{ textAlign: 'center', color: '#e11d48', fontWeight: '600' }}>{item.total_refund}</td>
                      <td style={{ textAlign: 'right', fontWeight: '900', color: '#0f172a' }}>Rp {item.refund_value.toLocaleString()}</td>
                      <td style={{ textAlign: 'center' }}>
                        <span style={{
                          padding: '6px 12px',
                          borderRadius: '20px',
                          background: item.refund_rate_pct > 15 ? '#fef2f2' : '#f0fdf4',
                          color: item.refund_rate_pct > 15 ? '#e11d48' : '#166534',
                          fontWeight: '800',
                          fontSize: '12px'
                        }}>
                          {item.refund_rate_pct}%
                        </span>
                      </td>
                    </tr>
                    
                    {/* EXPANDED ROW */}
                    {selectedProduct === item.nama_produk && (
                      <tr className="expanded-row">
                        <td colSpan={5} style={{ padding: '0 16px 16px 40px', background: '#f8fafc' }}>
                          <div className="sku-detail-container">
                            {skuLoading ? (
                              <div style={{ padding: '24px', textAlign: 'center', color: '#6366f1', fontSize: '13px', fontWeight: '600' }}>
                                Loading variation details...
                              </div>
                            ) : (
                              <table className="stack-table sku-table">
                                <thead>
                                  <tr>
                                    <th>Variasi</th>
                                    <th>SKU</th>
                                    <th style={{ textAlign: 'center' }}>Terjual</th>
                                    <th style={{ textAlign: 'center' }}>Retur</th>
                                    <th style={{ textAlign: 'right' }}>Nilai Retur</th>
                                    <th style={{ textAlign: 'center' }}>Rasio %</th>
                                  </tr>
                                </thead>
                                <tbody>
                                  {skuDetails.length === 0 ? (
                                    <tr><td colSpan={6} style={{ textAlign: 'center', padding: '16px', fontSize: '13px', color: '#94a3b8' }}>Tidak ada data SKU</td></tr>
                                  ) : (
                                    skuDetails.map((sku, idx) => (
                                      <tr key={idx}>
                                        <td style={{ fontWeight: '600' }}>{sku.nama_variasi}</td>
                                        <td style={{ fontSize: '12px', color: '#64748b' }}>{sku.sku}</td>
                                        <td style={{ textAlign: 'center' }}>{sku.total_terjual}</td>
                                        <td style={{ textAlign: 'center', color: '#ef4444', fontWeight: '600' }}>{sku.total_refund}</td>
                                        <td style={{ textAlign: 'right', fontWeight: '700' }}>Rp {sku.refund_value.toLocaleString()}</td>
                                        <td style={{ textAlign: 'center' }}>
                                          <span style={{
                                            padding: '4px 8px',
                                            borderRadius: '12px',
                                            background: sku.refund_rate_pct > 15 ? '#fef2f2' : '#f0fdf4',
                                            color: sku.refund_rate_pct > 15 ? '#e11d48' : '#166534',
                                            fontWeight: '800',
                                            fontSize: '11px'
                                          }}>
                                            {sku.refund_rate_pct}%
                                          </span>
                                        </td>
                                      </tr>
                                    ))
                                  )}
                                </tbody>
                              </table>
                            )}
                          </div>
                        </td>
                      </tr>
                    )}
                  </React.Fragment>
                ))}
              </tbody>
            </table>
          </div>

          {/* Pagination */}
          <div style={{ marginTop: '32px', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <div style={{ fontSize: '13px', color: '#94a3b8', fontWeight: '500' }}>
              Showing <span style={{ color: '#1e293b', fontWeight: '700' }}>{indexOfFirstItem + 1}-{Math.min(indexOfLastItem, filtered.length)}</span> of {filtered.length} entries
            </div>
            <div style={{ display: 'flex', gap: '6px' }}>
              <button
                disabled={currentPage === 1}
                onClick={() => setCurrentPage(prev => prev - 1)}
                className="page-btn"
              >
                Prev
              </button>
              {[...Array(totalPages)].map((_, i) => (
                (i + 1 === 1 || i + 1 === totalPages || Math.abs(currentPage - (i + 1)) <= 1) && (
                  <button
                    key={i}
                    onClick={() => setCurrentPage(i + 1)}
                    className={`page-btn ${currentPage === i + 1 ? 'active' : ''}`}
                  >
                    {i + 1}
                  </button>
                )
              ))}
              <button
                disabled={currentPage === totalPages}
                onClick={() => setCurrentPage(prev => prev + 1)}
                className="page-btn"
              >
                Next
              </button>
            </div>
          </div>
        </div>

        <style jsx>{`
        .premium-card {
            background: white;
            border-radius: 24px;
            box-shadow: 0 10px 15px -3px rgb(0 0 0 / 0.05);
            border: 1px solid #f1f5f9;
        }
        .premium-input {
            width: 320px;
            padding: 12px 20px;
            border-radius: 12px;
            border: 1px solid #e2e8f0;
            background: #f8fafc;
            font-size: 14px;
            font-weight: 500;
            outline: none;
            transition: all 0.2s;
        }
        .premium-input:focus {
            border-color: #6366f1;
            background: white;
            box-shadow: 0 0 0 4px rgb(99 102 241 / 0.1);
        }
        .export-btn {
            padding: 0 18px; height: 42px; font-size: 13px; background: transparent; color: #64748b;
            border: 1px solid #e2e8f0; border-radius: 10px; font-weight: 600; cursor: pointer;
            display: flex; align-items: center; gap: 8px; transition: all 0.2s ease; white-space: nowrap;
        }
        .export-btn:hover:not(:disabled) {
            border-color: #6366f1; color: #6366f1;
        }
        .export-btn:disabled { background: #f1f5f9; color: #94a3b8; cursor: not-allowed; }
        @keyframes spin { to { transform: rotate(360deg); } }
        
        .premium-table {
            width: 100%;
            border-collapse: separate;
            border-spacing: 0 4px;
        }
        .premium-table th {
            padding: 12px 16px;
            color: #94a3b8;
            font-size: 11px;
            font-weight: 800;
            text-transform: uppercase;
            letter-spacing: 0.1em;
        }
        .premium-table td {
            padding: 16px;
            background: #fcfdfe;
            border-top: 1px solid #f1f5f9;
            border-bottom: 1px solid #f1f5f9;
            font-size: 14px;
        }
        .premium-table tr td:first-child { border-left: 1px solid #f1f5f9; border-top-left-radius: 12px; border-bottom-left-radius: 12px; }
        .premium-table tr td:last-child { border-right: 1px solid #f1f5f9; border-top-right-radius: 12px; border-bottom-right-radius: 12px; }
        
        .premium-table tbody tr:hover td {
            background: #f8fafc;
        }

        .active-row td {
            background: #f8fafc !important;
            border-bottom: none !important;
        }

        .expanded-row td {
            border-top: none !important;
            border-bottom: 1px solid #f1f5f9 !important;
            border-left: 1px solid #f1f5f9 !important;
            border-right: 1px solid #f1f5f9 !important;
        }

        .sku-detail-container {
            background: white;
            border-radius: 16px;
            padding: 16px;
            box-shadow: inset 0 2px 4px 0 rgba(0, 0, 0, 0.05);
            border: 1px solid #e2e8f0;
        }

        .sku-table {
            width: 100%;
            border-collapse: collapse;
        }
        .sku-table th {
            text-align: left;
            padding: 8px 12px;
            font-size: 10px;
            color: #64748b;
            border-bottom: 1px solid #f1f5f9;
        }
        .sku-table td {
            padding: 12px;
            border-bottom: 1px solid #f8fafc;
            font-size: 13px;
        }

        .page-btn {
            padding: 8px 14px;
            border-radius: 10px;
            border: 1px solid #e2e8f0;
            background: white;
            color: #475569;
            font-weight: 700;
            font-size: 13px;
            cursor: pointer;
            transition: all 0.2s;
        }
        .page-btn.active {
            background: #6366f1;
            color: white;
            border-color: #6366f1;
        }
        .page-btn:disabled {
            opacity: 0.5;
            cursor: not-allowed;
        }
      `}</style>
      </div>
    </>
  );
}
