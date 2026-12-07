"use client";
import React, { useState, useEffect } from 'react';
import { useAuth } from '@/features/insight/auth-context';
import Topbar from '@/features/insight/components/Topbar';

const Sparkline = ({ data }: any) => {
  const width = 120;
  const height = 32;
  const padding = 4;
  const max = Math.max(...data);
  const min = Math.min(...data);
  const range = max - min || 1;
  const points = data.map((val: any, i: any) => {
    const x = padding + (i / (data.length - 1)) * (width - 2 * padding);
    const y = padding + (height - 2 * padding) - ((val - min) / range) * (height - 2 * padding);
    return `${x},${y}`;
  }).join(' ');

  // Determine trend color based on Q5 vs Q4
  const isUp = data[data.length - 1] >= data[data.length - 2];
  const color = isUp ? '#10b981' : '#ef4444';

  return (
    <svg width={width} height={height} style={{ overflow: 'visible' }}>
      <polyline fill="none" stroke={color} strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" points={points} />
      {data.map((val: any, i: any) => {
        const x = padding + (i / (data.length - 1)) * (width - 2 * padding);
        const y = padding + (height - 2 * padding) - ((val - min) / range) * (height - 2 * padding);
        return <circle key={i} cx={x} cy={y} r="3.5" fill="#ffffff" stroke={color} strokeWidth="2" />;
      })}
    </svg>
  );
};

export default function RiskSalesTrendPage() {
  const { authFetch } = useAuth();
  const [data, setData] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [search, setSearch] = useState("");
  const [sortConfig, setSortConfig] = useState({ key: 'growth_pct', direction: 'desc' });
  const [viewTab, setViewTab] = useState('product'); // 'product' or 'variation'
  const [currentPage, setCurrentPage] = useState(1);
  const [itemsPerPage] = useState(10);
  const [isExporting, setIsExporting] = useState(false);

  useEffect(() => {
    // Check sessionStorage cache first
    const cachedData = sessionStorage.getItem('provio_riskguard_sales_trend_cache');
    let hasCache = false;
    if (cachedData) {
      try {
        setData(JSON.parse(cachedData) || []);
        setLoading(false); // Instantly loaded!
        hasCache = true;
      } catch (e: any) {
        console.error('Failed to parse cached RiskGuard sales trend:', e);
      }
    }

    authFetch('/api/v1/insight/riskguard/sales-trend')
      .then(res => res.json())
      .then(json => {
        const freshData = Array.isArray(json) ? json : [];
        setData(freshData);
        try {
          sessionStorage.setItem('provio_riskguard_sales_trend_cache', JSON.stringify(freshData));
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
      const headers = ["Produk", "Variasi", "SKU", "W1", "W2", "Q3", "Q4", "Q5", "Growth %", "Status"];
      const csvContent = [
        headers.join(","),
        ...filtered.map(item => [
          `"${item.nama_produk}"`,
          `"${item.nama_variasi}"`,
          `"${item.sku}"`,
          item.q1,
          item.q2,
          item.q3,
          item.q4,
          item.q5,
          item.growth_pct,
          item.risk_status
        ].join(","))
      ].join("\n");

      const blob = new Blob([csvContent], { type: 'text/csv;charset=utf-8;' });
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.setAttribute("download", `risk_sales_trend_${new Date().toISOString().split('T')[0]}.csv`);
      document.body.appendChild(link);
      link.click();
      document.body.removeChild(link);
      URL.revokeObjectURL(url);
      setIsExporting(false);
    }, 800);
  };

  const aggregateByProduct = (rawData: any) => {
    const map = new Map();
    rawData.forEach((item: any) => {
      const key = item.nama_produk;
      if (!map.has(key)) {
        map.set(key, {
          nama_produk: item.nama_produk,
          sku: 'Aggregated View',
          nama_variasi: '',
          q1: 0, q2: 0, q3: 0, q4: 0, q5: 0
        });
      }
      const agg = map.get(key);
      agg.q1 += item.q1 || 0;
      agg.q2 += item.q2 || 0;
      agg.q3 += item.q3 || 0;
      agg.q4 += item.q4 || 0;
      agg.q5 += item.q5 || 0;
    });

    return Array.from(map.values()).map(item => {
      const growth_pct = item.q4 > 0 ? Number(((item.q5 - item.q4) / item.q4 * 100).toFixed(2)) : 0;
      let risk_status = '🔍 ANALYZED';
      const { q1, q2, q3, q4, q5 } = item;
      if (q1 === 0 && q2 === 0 && q3 === 0 && q4 === 0 && q5 > 0) risk_status = '🚀 NEW SPIKE';
      else if (q1 === 0 && q2 === 0) risk_status = '🆕 NEW PRODUCT';
      else if (q5 > q4 && q4 > q3 && q3 > q2) risk_status = '🔥 STRONG UP TREND';
      else if (q5 > q4 * 1.5) risk_status = '🚀 ACCELERATING';
      else if (q4 < q3 && q5 > q4) risk_status = '🔄 REBOUND';
      else if (q5 < q4 && q4 >= q3) risk_status = '⚠️ TREND MENURUN';
      else if (q5 < q4 && q4 < q3) risk_status = '📉 PENJUALAN TURUN';
      else if (Math.abs(q5 - q4) <= q4 * 0.1 && Math.abs(q4 - q3) <= q3 * 0.1) risk_status = '⚖️ STABLE DEMAND';

      return { ...item, growth_pct, risk_status };
    });
  };

  const displayData = viewTab === 'product' ? aggregateByProduct(data) : data;

  const sortedData = [...displayData].sort((a, b) => {
    if (a[sortConfig.key] < b[sortConfig.key]) return sortConfig.direction === 'asc' ? -1 : 1;
    if (a[sortConfig.key] > b[sortConfig.key]) return sortConfig.direction === 'asc' ? 1 : -1;
    return 0;
  });

  const filtered = sortedData.filter(d =>
    d.nama_produk.toLowerCase().includes(search.toLowerCase()) ||
    (d.sku && d.sku.toLowerCase().includes(search.toLowerCase()))
  );

  const indexOfLastItem = currentPage * itemsPerPage;
  const indexOfFirstItem = indexOfLastItem - itemsPerPage;
  const currentItems = filtered.slice(indexOfFirstItem, indexOfLastItem);
  const totalPages = Math.ceil(filtered.length / itemsPerPage);

  if (loading) return (
    <div style={{ display: 'flex', height: '80vh', alignItems: 'center', justifyContent: 'center' }}>
      <p style={{ color: '#6366f1', fontWeight: '800', letterSpacing: '0.15em' }}>ANALYZING SALES MOMENTUM...</p>
    </div>
  );

  return (
    <>
      <Topbar
        title="Sales Trend Risk"
        subtitle="Analyze sales velocity across quintiles to detect decaying product life cycles."
      />
      <div style={{ padding: '24px', background: '#f8fafc', minHeight: '100vh' }}>
        <div className="premium-card" style={{ padding: '32px' }}>
          <div style={{ marginBottom: '32px', display: 'flex', gap: '16px', alignItems: 'center', justifyContent: 'space-between' }}>
            <div style={{ display: 'flex', background: '#f1f5f9', padding: '4px', borderRadius: '12px', gap: '4px' }}>
              <button
                onClick={() => { setViewTab('product'); setCurrentPage(1); }}
                className={`tab-btn-risk ${viewTab === 'product' ? 'active' : ''}`}
              >
                Nama Produk
              </button>
              <button
                onClick={() => { setViewTab('variation'); setCurrentPage(1); }}
                className={`tab-btn-risk ${viewTab === 'variation' ? 'active' : ''}`}
              >
                Nama Variasi
              </button>
            </div>
            <div style={{ display: 'flex', gap: '12px', alignItems: 'center', flex: 1, justifyContent: 'flex-end' }}>
              <div style={{ position: 'relative', width: '100%', maxWidth: '300px' }}>
                <input
                  type="text"
                  placeholder="Search SKU or products..."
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
                {isExporting ? 'Processing...' : 'Export CSV'}
              </button>
            </div>
          </div>

          <div style={{ overflowX: 'auto' }}>
            <table className="premium-table">
              <thead>
                <tr>
                  <th onClick={() => handleSort('nama_produk')} style={{ cursor: 'pointer' }}>Product & SKU {sortConfig.key === 'nama_produk' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}</th>
                  <th onClick={() => handleSort('q1')} style={{ textAlign: 'center', cursor: 'pointer' }}>Q1</th>
                  <th onClick={() => handleSort('q2')} style={{ textAlign: 'center', cursor: 'pointer' }}>Q2</th>
                  <th onClick={() => handleSort('q3')} style={{ textAlign: 'center', cursor: 'pointer' }}>Q3</th>
                  <th onClick={() => handleSort('q4')} style={{ textAlign: 'center', cursor: 'pointer' }}>Q4</th>
                  <th onClick={() => handleSort('q5')} style={{ textAlign: 'center', cursor: 'pointer' }}>Q5</th>
                  <th style={{ textAlign: 'center' }}>Trend Velocity</th>
                  <th onClick={() => handleSort('growth_pct')} style={{ textAlign: 'center', cursor: 'pointer' }}>Growth (%) {sortConfig.key === 'growth_pct' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}</th>
                  <th onClick={() => handleSort('risk_status')} style={{ textAlign: 'center', cursor: 'pointer' }}>Status {sortConfig.key === 'risk_status' ? (sortConfig.direction === 'asc' ? '↑' : '↓') : ''}</th>
                </tr>
              </thead>
              <tbody>
                {currentItems.map((item, i) => (
                  <tr key={i}>
                    <td>
                      <div style={{ fontWeight: '700', color: '#1e293b', display: 'flex', alignItems: 'center', flexWrap: 'wrap', gap: '8px' }}>
                        {item.nama_produk}
                        {item.nama_variasi && item.nama_variasi !== 'NO_VARIATION' && (
                          <span style={{
                            padding: '2px 8px',
                            background: '#f1f5f9',
                            borderRadius: '12px',
                            fontSize: '10px',
                            fontWeight: '600',
                            color: '#475569',
                            whiteSpace: 'nowrap'
                          }}>
                            {item.nama_variasi}
                          </span>
                        )}
                      </div>
                      <div style={{ fontSize: '11px', color: '#94a3b8', fontWeight: '600', marginTop: '4px' }}>{item.sku}</div>
                    </td>
                    <td style={{ textAlign: 'center', color: '#475569' }}>{item.q1}</td>
                    <td style={{ textAlign: 'center', color: '#475569' }}>{item.q2}</td>
                    <td style={{ textAlign: 'center', color: '#475569' }}>{item.q3}</td>
                    <td style={{ textAlign: 'center', color: '#475569' }}>{item.q4}</td>
                    <td style={{ textAlign: 'center', color: '#1e293b', fontWeight: '700' }}>{item.q5}</td>
                    <td style={{ textAlign: 'center' }}>
                      <Sparkline data={[item.q1, item.q2, item.q3, item.q4, item.q5]} />
                    </td>
                    <td style={{ textAlign: 'center', fontWeight: '900', color: item.growth_pct >= 0 ? '#10b981' : '#e11d48' }}>{item.growth_pct}%</td>
                    <td style={{ textAlign: 'center' }}>
                      <span style={{
                        padding: '6px 12px',
                        borderRadius: '8px',
                        fontSize: '11px',
                        fontWeight: '800',
                        background: item.risk_status.includes('🚀') || item.risk_status.includes('🔥') ? '#f0fdf4' : (item.risk_status.includes('📉') || item.risk_status.includes('⚠️') ? '#fef2f2' : '#f8fafc'),
                        color: item.risk_status.includes('🚀') || item.risk_status.includes('🔥') ? '#166534' : (item.risk_status.includes('📉') || item.risk_status.includes('⚠️') ? '#991b1b' : '#475569'),
                      }}>
                        {item.risk_status}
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
        .tab-btn-risk { padding: 8px 16px; border-radius: 10px; border: none; background: transparent; color: #64748b; font-weight: 700; font-size: 13px; cursor: pointer; transition: all 0.2s; }
        .tab-btn-risk.active { background: white; color: #0f172a; box-shadow: 0 4px 6px -1px rgba(0,0,0,0.05); }
        .premium-card { background: white; border-radius: 24px; box-shadow: 0 10px 15px -3px rgb(0 0 0 / 0.05); border: 1px solid #f1f5f9; }
        .premium-input { width: 320px; padding: 12px 20px; border-radius: 12px; border: 1px solid #e2e8f0; background: #f8fafc; font-size: 14px; font-weight: 500; outline: none; transition: all 0.2s; }
        .premium-input:focus { border-color: #6366f1; background: white; box-shadow: 0 0 0 4px rgb(99 102 241 / 0.1); }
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
        .page-btn.active { background: #6366f1; color: white; border-color: #6366f1; }
        .page-btn:disabled { opacity: 0.5; cursor: not-allowed; }
      `}</style>
      </div>
    </>
  );
}
