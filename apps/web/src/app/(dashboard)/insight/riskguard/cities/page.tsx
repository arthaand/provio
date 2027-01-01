"use client";
import { useAuth } from '@/features/insight/auth-context';
import React, { useState, useEffect } from 'react';
import Topbar from '@/features/insight/components/Topbar';

export default function RiskCitiesPage() {
  const { authFetch } = useAuth();
  const [data, setData] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [search, setSearch] = useState("");
  const [sortConfig, setSortConfig] = useState({ key: 'return_rate', direction: 'desc' });
  const [currentPage, setCurrentPage] = useState(1);
  const [isExporting, setIsExporting] = useState(false);
  const [itemsPerPage] = useState(10);

  // City Detail State
  const [selectedCity, setSelectedCity] = useState<any>(null);
  const [cityDetails, setCityDetails] = useState<any[]>([]);
  const [cityLoading, setCityLoading] = useState(false);

  useEffect(() => {
    // Check sessionStorage cache first
    const cachedData = sessionStorage.getItem('provio_riskguard_cities_cache');
    let hasCache = false;
    if (cachedData) {
      try {
        setData(JSON.parse(cachedData) || []);
        setLoading(false); // Instantly loaded!
        hasCache = true;
      } catch (e: any) {
        console.error('Failed to parse cached RiskGuard cities data:', e);
      }
    }

    authFetch('/api/v1/insight/riskguard/cities')
      .then(res => res.json())
      .then(json => {
        const freshData = Array.isArray(json) ? json : [];
        setData(freshData);
        try {
          sessionStorage.setItem('provio_riskguard_cities_cache', JSON.stringify(freshData));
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

  const fetchCityDetails = async (city: any) => {
    if (selectedCity === city) {
      setSelectedCity(null);
      return;
    }
    
    setCityLoading(true);
    setSelectedCity(city);
    setCityDetails([]);
    try {
      const res = await authFetch(`/api/v1/insight/riskguard/cities/sku?city=${encodeURIComponent(city)}`);
      const json = await res.json();
      if (!res.ok) throw new Error(json.error || "Failed to fetch");
      setCityDetails(Array.isArray(json) ? json : []);
    } catch (err: any) {
      console.error("Failed to fetch city details", err);
      setCityDetails([]);
    } finally {
      setCityLoading(false);
    }
  };

  const downloadCSV = () => {
    if (!filtered.length) return;
    setIsExporting(true);

    setTimeout(() => {
      const headers = ["Kota", "Total Qty", "Total Retur", "Rasio Retur %", "Status"];
      const csvContent = [
        headers.join(","),
        ...filtered.map(item => [
          `"${item.kota}"`,
          item.total_qty,
          item.total_return,
          item.return_rate.toFixed(2),
          item.status
        ].join(","))
      ].join("\n");

      const blob = new Blob([csvContent], { type: 'text/csv;charset=utf-8;' });
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.setAttribute("download", "risk_city_analysis.csv");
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

  const filtered = sortedData.filter(d => d.kota.toLowerCase().includes(search.toLowerCase()));

  const indexOfLastItem = currentPage * itemsPerPage;
  const indexOfFirstItem = indexOfLastItem - itemsPerPage;
  const currentItems = filtered.slice(indexOfFirstItem, indexOfLastItem);
  const totalPages = Math.ceil(filtered.length / itemsPerPage);

  if (loading) return (
    <div style={{ display: 'flex', height: '80vh', alignItems: 'center', justifyContent: 'center' }}>
      <p style={{ color: '#64748b', fontWeight: '600', letterSpacing: '0.1em' }}>MAPPING GEOGRAPHIC RISKS...</p>
    </div>
  );

  return (
    <>
      <Topbar title="City Risk Analysis" subtitle="Identify regional return hotspots and optimize logistical strategies per city." />
      <div style={{ padding: '40px', background: '#f8fafc', minHeight: '100vh' }}>


        <div className="premium-card" style={{ padding: '32px' }}>
          <div style={{ marginBottom: '32px', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <input
              type="text"
              placeholder="Search city..."
              className="premium-input"
              value={search}
              onChange={(e) => { setSearch(e.target.value); setCurrentPage(1); }}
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

          <div style={{ overflowX: 'auto' }}>
            <table className="stack-table premium-table">
              <thead>
                <tr>
                  <th onClick={() => handleSort('kota')} style={{ cursor: 'pointer' }}>City {sortConfig.key === 'kota' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}</th>
                  <th onClick={() => handleSort('total_qty')} style={{ textAlign: 'center', cursor: 'pointer' }}>Total Qty {sortConfig.key === 'total_qty' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}</th>
                  <th onClick={() => handleSort('total_return')} style={{ textAlign: 'center', cursor: 'pointer' }}>Total Retur {sortConfig.key === 'total_return' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}</th>
                  <th onClick={() => handleSort('return_rate')} style={{ textAlign: 'center', cursor: 'pointer' }}>  Retur Rasio(%) {sortConfig.key === 'return_rate' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}</th>
                  <th onClick={() => handleSort('status')} style={{ textAlign: 'center', cursor: 'pointer' }}>Status {sortConfig.key === 'status' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}</th>
                </tr>
              </thead>
              <tbody>
                {currentItems.map((item, i) => (
                  <React.Fragment key={i}>
                    <tr 
                      onClick={() => fetchCityDetails(item.kota)}
                      style={{ cursor: 'pointer' }}
                      className={selectedCity === item.kota ? 'active-row' : ''}
                    >
                      <td style={{ fontWeight: '700', color: '#1e293b' }}>
                        <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                          <span style={{ 
                            fontSize: '10px', 
                            transition: 'transform 0.2s',
                            transform: selectedCity === item.kota ? 'rotate(90deg)' : 'rotate(0deg)',
                            color: '#6366f1'
                          }}>▶</span>
                          {item.kota}
                        </div>
                      </td>
                      <td style={{ textAlign: 'center', color: '#475569' }}>{item.total_qty}</td>
                      <td style={{ textAlign: 'center', color: '#e11d48', fontWeight: '600' }}>{item.total_return}</td>
                      <td style={{ textAlign: 'center', fontWeight: '900', color: '#e11d48' }}>{item.return_rate.toFixed(1)}%</td>
                      <td style={{ textAlign: 'center' }}>
                        <span style={{
                          padding: '6px 12px',
                          borderRadius: '8px',
                          fontSize: '11px',
                          fontWeight: '800',
                          background: item.status.includes('🚨') ? '#fef2f2' : (item.status.includes('⚠️') ? '#fffbeb' : '#f0fdf4'),
                          color: item.status.includes('🚨') ? '#991b1b' : (item.status.includes('⚠️') ? '#92400e' : '#166534'),
                        }}>
                          {item.status}
                        </span>
                      </td>
                    </tr>

                    {/* EXPANDED ROW */}
                    {selectedCity === item.kota && (
                      <tr className="expanded-row">
                        <td colSpan={5} style={{ padding: '0 16px 16px 40px', background: '#f8fafc' }}>
                          <div className="sku-detail-container">
                            {cityLoading ? (
                              <div style={{ padding: '24px', textAlign: 'center', color: '#6366f1', fontSize: '13px', fontWeight: '600' }}>
                                Loading return details...
                              </div>
                            ) : (
                              <table className="stack-table sku-table">
                                <thead>
                                  <tr>
                                    <th>Produk</th>
                                    <th>SKU</th>
                                    <th style={{ textAlign: 'center' }}>Terjual</th>
                                    <th style={{ textAlign: 'center' }}>Retur</th>
                                    <th style={{ textAlign: 'right' }}>Nilai Retur</th>
                                    <th style={{ textAlign: 'center' }}>Rasio %</th>
                                  </tr>
                                </thead>
                                <tbody>
                                  {cityDetails.length === 0 ? (
                                    <tr><td colSpan={6} style={{ textAlign: 'center', padding: '16px', fontSize: '13px', color: '#94a3b8' }}>Tidak ada data retur produk</td></tr>
                                  ) : (
                                    cityDetails.map((sku, idx) => (
                                      <tr key={idx}>
                                        <td style={{ fontWeight: '600' }}>{sku.nama_produk} {sku.nama_variasi !== 'NO_VARIATION' ? `(${sku.nama_variasi})` : ''}</td>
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
        @keyframes spin {
          from { transform: rotate(0deg); }
          to { transform: rotate(360deg); }
        }
        .premium-card { background: white; border-radius: 24px; box-shadow: 0 10px 15px -3px rgb(0 0 0 / 0.05); border: 1px solid #f1f5f9; }
        .premium-input { width: 320px; padding: 12px 20px; border-radius: 12px; border: 1px solid #e2e8f0; background: #f8fafc; font-size: 14px; font-weight: 500; outline: none; transition: all 0.2s; }
        .premium-input:focus { border-color: #10b981; background: white; box-shadow: 0 0 0 4px rgb(16 185 129 / 0.1); }
        .download-btn { padding: 12px 24px; background: #0f172a; color: white; border: none; border-radius: 12px; font-weight: 700; cursor: pointer; transition: all 0.2s; }
        .download-btn:hover { background: #1e293b; transform: translateY(-2px); box-shadow: 0 4px 12px rgb(0 0 0 / 0.1); }
        .premium-table { width: 100%; border-collapse: separate; border-spacing: 0 8px; }
        .premium-table th { padding: 12px 16px; color: #94a3b8; font-size: 11px; font-weight: 800; text-transform: uppercase; letter-spacing: 0.1em; }
        .premium-table td { padding: 16px; background: #fcfdfe; border-top: 1px solid #f1f5f9; border-bottom: 1px solid #f1f5f9; font-size: 14px; }
        .premium-table tr td:first-child { border-left: 1px solid #f1f5f9; border-top-left-radius: 12px; border-bottom-left-radius: 12px; }
        .premium-table tr td:last-child { border-right: 1px solid #f1f5f9; border-top-right-radius: 12px; border-bottom-right-radius: 12px; }
        .page-btn { padding: 8px 14px; border-radius: 10px; border: 1px solid #e2e8f0; background: white; color: #475569; font-weight: 700; font-size: 13px; cursor: pointer; transition: all 0.2s; }
        .page-btn.active { background: #10b981; color: white; border-color: #10b981; }
        .page-btn:disabled { opacity: 0.5; cursor: not-allowed; }

        .premium-table tbody tr:hover td { background: #f8fafc; }
        .active-row td { background: #f8fafc !important; border-bottom: none !important; }
        .expanded-row td { border-top: none !important; border-bottom: 1px solid #f1f5f9 !important; border-left: 1px solid #f1f5f9 !important; border-right: 1px solid #f1f5f9 !important; }
        
        .sku-detail-container { background: white; border-radius: 16px; padding: 16px; box-shadow: inset 0 2px 4px 0 rgba(0, 0, 0, 0.05); border: 1px solid #e2e8f0; }
        .sku-table { width: 100%; border-collapse: collapse; }
        .sku-table th { text-align: left; padding: 8px 12px; font-size: 10px; color: #64748b; border-bottom: 1px solid #f1f5f9; }
        .sku-table td { padding: 12px; border-bottom: 1px solid #f8fafc; font-size: 13px; }
      `}</style>
      </div>
    </>
  );
}
