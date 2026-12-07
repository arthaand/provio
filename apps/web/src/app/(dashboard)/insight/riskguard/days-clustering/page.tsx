"use client";
import { useAuth } from '@/features/insight/auth-context';
import React, { useState, useEffect } from 'react';
import Topbar from '@/features/insight/components/Topbar';

const IconClock = () => <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round"><circle cx="12" cy="12" r="10"></circle><polyline points="12 6 12 12 16 14"></polyline></svg>;
const IconChevronLeft = () => <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><polyline points="15 18 9 12 15 6"></polyline></svg>;
const IconChevronRight = () => <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><polyline points="9 18 15 12 9 6"></polyline></svg>;
const IconX = () => <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round"><line x1="18" y1="6" x2="6" y2="18"></line><line x1="6" y1="6" x2="18" y2="18"></line></svg>;

export default function ProfitOSDaysClusteringPage() {
  const { authFetch } = useAuth();
  const [clusters, setClusters] = useState<Record<string, any>>({});
  const [loading, setLoading] = useState(true);
  const [searchTerm, setSearchTerm] = useState("");
  const [selectedProduct, setSelectedProduct] = useState<any>(null);
  const [pages, setPages] = useState<Record<string, number>>({
    "🔥 Sangat Aktif (0-3 Hari)": 1,
    "⭐ Aktif (4-7 Hari)": 1,
    "⚠️ Mulai Melambat (8-14 Hari)": 1,
    "🐢 Berisiko Pasif (15-30 Hari)": 1,
    "❄️ Produk Pasif (>30 Hari)": 1
  });
  const [isExporting, setIsExporting] = useState(false);
  const itemsPerPage = 5;

  useEffect(() => {
    // Check sessionStorage cache first
    const cachedData = sessionStorage.getItem('provio_riskguard_days_clustering_cache');
    let hasCache = false;
    if (cachedData) {
      try {
        setClusters(JSON.parse(cachedData));
        setLoading(false); // Instantly loaded!
        hasCache = true;
      } catch (e: any) {
        console.error('Failed to parse cached RiskGuard days clustering:', e);
      }
    }

    authFetch('/api/v1/insight/riskguard/days-clustering')
      .then(res => res.json())
      .then(json => {
        setClusters(json);
        try {
          sessionStorage.setItem('provio_riskguard_days_clustering_cache', JSON.stringify(json));
        } catch (e: any) {
          console.warn("Storage quota exceeded, skipping cache save.");
        }
        setLoading(false);
      })
      .catch(err => {
        console.error(err);
        if (!hasCache) setLoading(false);
      });
  }, []);

  const handlePageChange = (cat: any, direction: any, totalPages: any) => {
    setPages(prev => {
      const currentPage = prev[cat] || 1;
      let newPage = currentPage + direction;
      if (newPage < 1) newPage = 1;
      if (newPage > totalPages) newPage = totalPages;
      return { ...prev, [cat]: newPage };
    });
  };

  if (loading) return (
    <div style={{ padding: '40px', display: 'flex', height: '80vh', alignItems: 'center', justifyContent: 'center' }}>
      <div className="db-loader"></div>
    </div>
  );

  const exportCSV = () => {
    setIsExporting(true);
    setTimeout(() => {
      const headers = ["Kategori", "Nama Produk", "Hari Terakhir Terjual", "Profit", "Return on COGS (%)", "Total Terjual"];
      const rows: any[] = [];
      Object.entries(clusters).forEach(([clusterName, items]) => {
        items.forEach((item: any) => {
          rows.push([
            `"${clusterName}"`,
            `"${item.product_name.replace(/"/g, '""')}"`,
            `"${item.hari_terakhir_terjual}"`,
            item.profit,
            item.return_on_cogs,
            item.total_qty
          ]);
        });
      });

      const content = [headers, ...rows].map(e => e.join(",")).join("\n");
      const blob = new Blob([content], { type: 'text/csv' });
      const url = window.URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `Segmentasi_Hari_${new Date().toISOString().split('T')[0]}.csv`;
      a.click();
      window.URL.revokeObjectURL(url);
      setIsExporting(false);
    }, 800);
  };

  const categories = [
    "🔥 Sangat Aktif (0-3 Hari)",
    "⭐ Aktif (4-7 Hari)",
    "⚠️ Mulai Melambat (8-14 Hari)",
    "🐢 Berisiko Pasif (15-30 Hari)",
    "❄️ Produk Pasif (>30 Hari)"
  ];

  return (
    <>
      <Topbar title="Segmentasi Siklus Penjualan" subtitle="Segmentasi produk berdasarkan tingkat aktivitas dan recency (jumlah hari sejak penjualan terakhir)." />
      <div style={{ padding: '24px', background: '#f8fafc', minHeight: '100vh', position: 'relative' }}>
        <div className="search-actions-wrapper">
          <input
            type="text"
            placeholder="Cari nama produk..."
            value={searchTerm}
            onChange={(e) => setSearchTerm(e.target.value)}
            className="search-input"
          />
          <button
            onClick={exportCSV}
            disabled={isExporting}
            className="export-btn"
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
                <span>Download CSV</span>
              </>
            )}
          </button>
        </div>

        <div className="days-clustering-grid">
          {categories.map((cat, idx) => {
            const catData = (clusters[cat] || []).filter((item: any) => {
              if (!searchTerm) return true;
              return item.product_name?.toLowerCase().includes(searchTerm.toLowerCase());
            });

            const currentPage = pages[cat] || 1;
            const totalPages = Math.max(1, Math.ceil(catData.length / itemsPerPage));
            const startIndex = (currentPage - 1) * itemsPerPage;
            const visibleData = catData.slice(startIndex, startIndex + itemsPerPage);

            return (
              <div key={idx} className="cluster-column">
                <div className="cluster-header">
                  <span className="cluster-title">{cat.split('(')[0].trim()}</span>
                  <span className="cluster-count">{catData.length}</span>
                </div>
                <div className="cluster-subtitle" style={{ fontSize: '11px', color: '#64748b', marginBottom: '16px', fontWeight: '600' }}>
                  ({cat.split('(')[1]}
                </div>
                <div className="cluster-body">
                  {visibleData.length > 0 ? (
                    visibleData.map((item: any, i: any) => (
                      <div
                        key={i}
                        className="product-card"
                        onClick={() => setSelectedProduct(item)}
                      >
                        <div className="card-top">
                          <div className="prod-name">{item.product_name}</div>
                        </div>
                        <div style={{ display: 'flex', alignItems: 'center', gap: '6px', background: '#f8fafc', padding: '6px 10px', borderRadius: '8px', marginBottom: '12px' }}>
                          <IconClock />
                          <span style={{ fontSize: '11px', fontWeight: '800', color: '#334155' }}>{item.hari_terakhir_terjual}</span>
                        </div>
                        <div className="card-stats">
                          <div className="stat-item">
                            <span className="label">Profit</span>
                            <span className="val" style={{ color: item.profit >= 0 ? '#10b981' : '#ef4444' }}>Rp {Math.round(item.profit).toLocaleString('id-ID')}</span>
                          </div>
                          <div className="stat-item">
                            <span className="label">Return on COGS</span>
                            <span className="val">{item.return_on_cogs}%</span>
                          </div>
                          <div className="stat-item">
                            <span className="label">Terjual</span>
                            <span className="val">{item.total_qty}</span>
                          </div>
                        </div>
                      </div>
                    ))
                  ) : (
                    <div className="empty-state">Tidak ada produk</div>
                  )}
                </div>

                {catData.length > itemsPerPage && (
                  <div className="cluster-pagination">
                    <button
                      onClick={() => handlePageChange(cat, -1, totalPages)}
                      disabled={currentPage === 1}
                      className="p-btn"
                    >
                      <IconChevronLeft />
                    </button>
                    <span className="p-info">{currentPage} / {totalPages}</span>
                    <button
                      onClick={() => handlePageChange(cat, 1, totalPages)}
                      disabled={currentPage >= totalPages}
                      className="p-btn"
                    >
                      <IconChevronRight />
                    </button>
                  </div>
                )}
              </div>
            );
          })}
        </div>

        {/* POPUP MODAL */}
        {selectedProduct && (
          <div className="modal-backdrop" onClick={() => setSelectedProduct(null)}>
            <div className="modal-container" onClick={(e) => e.stopPropagation()}>
              <div className="modal-header">
                <div>
                  <h3 className="modal-title">{selectedProduct.product_name}</h3>
                  <div style={{ display: 'flex', gap: '10px', marginTop: '8px', flexWrap: 'wrap' }}>
                    <span className="badge-cat">{selectedProduct.kinerja_hari}</span>
                    <span className="badge-prod">{selectedProduct.kinerja_produk}</span>

                  </div>
                </div>
                <button className="close-btn" onClick={() => setSelectedProduct(null)}>
                  <IconX />
                </button>
              </div>

              <div className="modal-body">
                {/* 3 Main Financial Metrics */}
                <div className="main-metrics-grid">
                  <div className="metric-box">
                    <span className="m-label">Pendapatan Kotor</span>
                    <span className="m-val">Rp {Math.round(selectedProduct.revenue).toLocaleString('id-ID')}</span>
                  </div>
                  <div className="metric-box">
                    <span className="m-label">Total Biaya & HPP</span>
                    <span className="m-val" style={{ color: '#ef4444' }}>Rp {Math.round(selectedProduct.total_cost).toLocaleString('id-ID')}</span>
                  </div>
                  <div className="metric-box">
                    <span className="m-label">Keuntungan Bersih (Profit)</span>
                    <span className="m-val" style={{ color: selectedProduct.profit >= 0 ? '#10b981' : '#ef4444' }}>
                      Rp {Math.round(selectedProduct.profit).toLocaleString('id-ID')}
                    </span>
                  </div>
                </div>

                <div className="section-title">Rincian Efisiensi & Performa</div>
                <div className="details-grid">
                  <div className="detail-item">
                    <span className="d-label">Total Terjual (Qty)</span>
                    <span className="d-val">{Math.round(selectedProduct.total_qty)} Unit</span>
                  </div>
                  <div className="detail-item">
                    <span className="d-label">Skor Performa</span>
                    <span className="d-val">{selectedProduct.performa_score} / 100</span>
                  </div>
                  <div className="detail-item">
                    <span className="d-label">Margin Keuntungan</span>
                    <span className="d-val">{selectedProduct.margin_pct.toFixed(1)}%</span>
                  </div>
                  <div className="detail-item">
                    <span className="d-label">Return on COGS</span>
                    <span className="d-val">{selectedProduct.return_on_cogs}%</span>
                  </div>
                  <div className="detail-item">
                    <span className="d-label">ROAS (Return on Ad Spend)</span>
                    <span className="d-val">{selectedProduct.roas_real}x</span>
                  </div>
                  <div className="detail-item">
                    <span className="d-label">Stabilitas Penjualan</span>
                    <span className="d-val">{selectedProduct.stability?.toFixed(2) || 0}</span>
                  </div>
                </div>

                <div className="section-title" style={{ marginTop: '24px' }}>Struktur Biaya Finansial</div>
                <div className="details-grid">
                  <div className="detail-item">
                    <span className="d-label">Total HPP (COGS)</span>
                    <span className="d-val">Rp {Math.round(selectedProduct.cogs_cost || 0).toLocaleString('id-ID')}</span>
                  </div>
                  <div className="detail-item">
                    <span className="d-label">Biaya Iklan</span>
                    <span className="d-val">Rp {Math.round(selectedProduct.ad_cost).toLocaleString('id-ID')}</span>
                  </div>
                  <div className="detail-item">
                    <span className="d-label">Biaya Admin Shopee</span>
                    <span className="d-val">Rp {Math.round(selectedProduct.admin_fee_nominal).toLocaleString('id-ID')}</span>
                  </div>
                  <div className="detail-item">
                    <span className="d-label">Biaya Layanan Promo</span>
                    <span className="d-val">Rp {Math.round(selectedProduct.promo_nominal).toLocaleString('id-ID')}</span>
                  </div>
                  <div className="detail-item">
                    <span className="d-label">Biaya Gratis Ongkir</span>
                    <span className="d-val">Rp {Math.round(selectedProduct.shipping_nominal).toLocaleString('id-ID')}</span>
                  </div>
                  <div className="detail-item">
                    <span className="d-label">Biaya Pemrosesan Pesanan</span>
                    <span className="d-val">Rp {Math.round(selectedProduct.processing_nominal).toLocaleString('id-ID')}</span>
                  </div>
                </div>
              </div>
            </div>
          </div>
        )}

        <style jsx>{`
        .cluster-column {
            background: #f1f5f9;
            border-radius: 20px;
            padding: 16px;
            min-height: 400px;
            border: 1px solid #e2e8f0;
            display: flex;
            flex-direction: column;
        }
        .cluster-header {
            display: flex;
            justify-content: space-between;
            align-items: center;
            padding: 0 4px;
        }
        .cluster-title {
            font-size: 13px;
            font-weight: 800;
            color: #1e293b;
            text-transform: uppercase;
            letter-spacing: 0.03em;
        }
        .cluster-count {
            background: white;
            padding: 4px 10px;
            border-radius: 100px;
            font-size: 12px;
            font-weight: 800;
            color: #64748b;
            box-shadow: 0 2px 4px rgba(0,0,0,0.05);
        }
        .cluster-body {
            display: flex;
            flex-direction: column;
            gap: 12px;
            flex-grow: 1;
        }
        .product-card {
            background: white;
            border-radius: 16px;
            padding: 16px;
            box-shadow: 0 4px 6px -1px rgba(0,0,0,0.05), 0 2px 4px -2px rgba(0,0,0,0.05);
            border: 1px solid transparent;
            cursor: pointer;
            transition: all 0.2s;
        }
        .product-card:hover {
            transform: translateY(-2px);
            border-color: #6366f1;
            box-shadow: 0 10px 15px -3px rgba(0,0,0,0.1);
        }
        .card-top {
            margin-bottom: 10px;
        }
        .prod-name {
            font-size: 12px;
            font-weight: 700;
            color: #1e293b;
            line-height: 1.4;
            display: -webkit-box;
            -webkit-line-clamp: 2;
            -webkit-box-orient: vertical;
            overflow: hidden;
        }
        .card-stats {
            display: grid;
            grid-template-columns: repeat(3, 1fr);
            gap: 6px;
            padding-top: 10px;
            border-top: 1px solid #f8fafc;
        }
        .stat-item {
            display: flex;
            flex-direction: column;
            gap: 2px;
        }
        .stat-item .label {
            font-size: 9px;
            font-weight: 700;
            color: #94a3b8;
            text-transform: uppercase;
        }
        .stat-item .val {
            font-size: 11px;
            font-weight: 800;
            color: #1e293b;
        }
        .cluster-pagination {
            display: flex;
            align-items: center;
            justify-content: center;
            gap: 12px;
            margin-top: 20px;
            padding-top: 16px;
            border-top: 1px solid #e2e8f0;
        }
        .p-btn {
            background: white;
            border: 1px solid #e2e8f0;
            width: 30px;
            height: 30px;
            border-radius: 8px;
            display: flex;
            align-items: center;
            justify-content: center;
            cursor: pointer;
            color: #64748b;
            transition: all 0.2s;
        }
        .p-btn:hover:not(:disabled) {
            background: #6366f1;
            color: white;
            border-color: #6366f1;
        }
        .p-btn:disabled {
            opacity: 0.3;
            cursor: not-allowed;
        }
        .p-info {
            font-size: 12px;
            font-weight: 800;
            color: #1e293b;
        }

        /* MODAL STYLES */
        .modal-backdrop {
            position: fixed;
            top: 0;
            left: 0;
            right: 0;
            bottom: 0;
            background: rgba(15, 23, 42, 0.6);
            backdrop-filter: blur(4px);
            display: flex;
            align-items: center;
            justify-content: center;
            z-index: 1000;
            animation: fadeIn 0.2s ease-out;
            padding: 24px;
        }
        .modal-container {
            background: white;
            border-radius: 24px;
            width: 100%;
            max-width: 680px;
            max-height: 90vh;
            overflow-y: auto;
            box-shadow: 0 25px 50px -12px rgba(0,0,0,0.25);
            animation: slideUp 0.2s ease-out;
            display: flex;
            flex-direction: column;
        }
        .modal-header {
            display: flex;
            justify-content: space-between;
            align-items: flex-start;
            padding: 24px;
            border-bottom: 1px solid #e2e8f0;
            background: #f8fafc;
            border-radius: 24px 24px 0 0;
        }
        .modal-title {
            font-size: 18px;
            font-weight: 800;
            color: #1e293b;
            line-height: 1.4;
            margin: 0;
        }
        .badge-cat {
            background: #fff1f2;
            color: #e11d48;
            padding: 4px 10px;
            border-radius: 8px;
            font-size: 11px;
            font-weight: 800;
            border: 1px solid #ffe4e6;
        }
        .badge-prod {
            background: #e0e7ff;
            color: #4f46e5;
            padding: 4px 10px;
            border-radius: 8px;
            font-size: 11px;
            font-weight: 800;
            border: 1px solid #c7d2fe;
        }
        .badge-rfm {
            background: #f1f5f9;
            color: #475569;
            padding: 4px 10px;
            border-radius: 8px;
            font-size: 11px;
            font-weight: 700;
        }
        .close-btn {
            background: white;
            border: 1px solid #e2e8f0;
            width: 36px;
            height: 36px;
            border-radius: 10px;
            display: flex;
            align-items: center;
            justify-content: center;
            cursor: pointer;
            color: #64748b;
            transition: all 0.2s;
        }
        .close-btn:hover {
            background: #ef4444;
            color: white;
            border-color: #ef4444;
        }
        .modal-body {
            padding: 24px;
        }
        .main-metrics-grid {
            display: grid;
            grid-template-columns: repeat(3, 1fr);
            gap: 16px;
            margin-bottom: 24px;
        }
        .metric-box {
            background: #f8fafc;
            border: 1px solid #e2e8f0;
            padding: 16px;
            border-radius: 16px;
            display: flex;
            flex-direction: column;
            gap: 4px;
        }
        .m-label {
            font-size: 11px;
            font-weight: 700;
            color: #64748b;
            text-transform: uppercase;
        }
        .m-val {
            font-size: 18px;
            font-weight: 900;
            color: #1e293b;
        }
        .section-title {
            font-size: 14px;
            font-weight: 800;
            color: #334155;
            margin-bottom: 16px;
            text-transform: uppercase;
            letter-spacing: 0.03em;
        }
        .details-grid {
            display: grid;
            grid-template-columns: repeat(2, 1fr);
            gap: 12px;
        }
        .detail-item {
            display: flex;
            justify-content: space-between;
            align-items: center;
            padding: 12px 16px;
            background: white;
            border: 1px solid #e2e8f0;
            border-radius: 12px;
        }
        .d-label {
            font-size: 12px;
            font-weight: 600;
            color: #64748b;
        }
        .d-val {
            font-size: 13px;
            font-weight: 800;
            color: #1e293b;
        }

        @keyframes fadeIn {
            from { opacity: 0; }
            to { opacity: 1; }
        }
        @keyframes slideUp {
            from { transform: translateY(20px); opacity: 0; }
            to { transform: translateY(0); opacity: 1; }
        }
        .empty-state {
            text-align: center;
            padding: 32px 16px;
            color: #94a3b8;
            font-size: 12px;
            font-weight: 500;
            background: rgba(255,255,255,0.3);
            border-radius: 12px;
            border: 1px dashed #cbd5e1;
        }
        .db-loader {
          width: 32px;
          height: 32px;
          border: 3px solid #e2e8f0;
          border-top-color: #6366f1;
          border-radius: 50%;
          animation: spin 1s linear infinite;
        }
        @keyframes spin { to { transform: rotate(360deg); } }

        .search-actions-wrapper {
          display: flex;
          justify-content: space-between;
          align-items: center;
          margin-bottom: 24px;
          gap: 16px;
        }
        .search-input {
          padding: 12px 20px;
          border-radius: 12px;
          border: 1px solid #e2e8f0;
          width: 340px;
          font-size: 14px;
          outline: none;
          background: white;
          box-shadow: 0 1px 3px rgba(0,0,0,0.05);
        }
        .export-btn {
          padding: 8px 16px;
          font-size: 13px;
          background: white;
          color: #64748b;
          border: 1px solid #e2e8f0;
          border-radius: 10px;
          font-weight: 600;
          cursor: pointer;
          display: flex;
          align-items: center;
          gap: 8px;
          transition: all 0.2s ease;
          height: 42px;
          box-shadow: 0 2px 4px rgba(0,0,0,0.02);
        }
        .export-btn:disabled {
          background: #f1f5f9;
          color: #94a3b8;
          cursor: not-allowed;
        }

        .days-clustering-grid {
          display: grid;
          grid-template-columns: repeat(5, 1fr);
          gap: 20px;
          align-items: start;
        }

        /* Responsive Breakpoints */
        @media (max-width: 1200px) {
          .days-clustering-grid {
            grid-template-columns: repeat(3, 1fr);
          }
        }
        @media (max-width: 900px) {
          .days-clustering-grid {
            grid-template-columns: repeat(2, 1fr);
          }
        }
        @media (max-width: 640px) {
          .days-clustering-grid {
            grid-template-columns: 1fr;
          }
          .search-actions-wrapper {
            flex-direction: column;
            align-items: stretch;
          }
          .search-input {
            width: 100%;
          }
          .export-btn {
            justify-content: center;
          }
          .main-metrics-grid {
            grid-template-columns: 1fr;
          }
          .details-grid {
            grid-template-columns: 1fr;
          }
        }
      `}</style>
      </div>
    </>
  );
}
