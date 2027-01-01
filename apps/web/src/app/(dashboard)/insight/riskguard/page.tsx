"use client";
import { useAuth } from '@/features/insight/auth-context';
import React, { useState, useEffect } from 'react';
import Topbar from '@/features/insight/components/Topbar';
import jsPDF from 'jspdf';
import autoTable from 'jspdf-autotable';


const IconShield = () => <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"></path></svg>;
const IconAlert = () => <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><circle cx="12" cy="12" r="10"></circle><line x1="12" y1="8" x2="12" y2="12"></line><line x1="12" y1="16" x2="12.01" y2="16"></line></svg>;
const IconTrendingDown = () => <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><polyline points="23 18 13.5 8.5 8.5 13.5 1 6"></polyline><polyline points="17 18 23 18 23 12"></polyline></svg>;
const IconTrendingUp = () => <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><polyline points="23 6 13.5 15.5 8.5 10.5 1 18"></polyline><polyline points="17 6 23 6 23 12"></polyline></svg>;
const IconBox = () => <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><path d="M21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16z"></path><polyline points="3.27 6.96 12 12.01 20.73 6.96"></polyline><line x1="12" y1="22.08" x2="12" y2="12"></line></svg>;

export default function RiskGuardDashboard() {
  const { authFetch } = useAuth();
  const [loading, setLoading] = useState(true);
  const [data, setData] = useState<{ returns: any[]; revenueDrop: any[] }>({
    returns: [],
    revenueDrop: []
  });

  useEffect(() => {
    // Check sessionStorage cache first
    const cachedData = sessionStorage.getItem('provio_riskguard_main_cache');
    let hasCache = false;
    if (cachedData) {
      try {
        setData(JSON.parse(cachedData));
        setLoading(false); // Instantly loaded!
        hasCache = true;
      } catch (e: any) {
        console.error('Failed to parse cached RiskGuard data:', e);
      }
    }

    const fetchData = async () => {
      try {
        const [retRes, revRes] = await Promise.all([
          authFetch('/api/v1/insight/riskguard/returns'),
          authFetch('/api/v1/insight/riskguard/revenue-drop')
        ]);
        const [retJson, revJson] = await Promise.all([retRes.json(), revRes.json()]);

        const freshData = {
          returns: Array.isArray(retJson) ? retJson : [],
          revenueDrop: Array.isArray(revJson) ? revJson : []
        };
        setData(freshData);
        try {
          sessionStorage.setItem('provio_riskguard_main_cache', JSON.stringify(freshData));
        } catch (e: any) {
          console.warn("Storage quota exceeded, skipping cache save.");
        }
      } catch (err: any) {
        console.error(err);
      } finally {
        setLoading(false);
      }
    };
    fetchData();
  }, []);

  if (loading) return (
    <div style={{ padding: '24px 28px', minHeight: '80vh', display: 'flex', flexDirection: 'column', fontFamily: 'Inter, system-ui, sans-serif' }}>
      {/* Style injection for Shimmer Animation */}
      <style dangerouslySetInnerHTML={{
        __html: `
        @keyframes shimmer {
          0% {
            background-position: -200% 0;
          }
          100% {
            background-position: 200% 0;
          }
        }
        .skeleton-shimmer {
          background: linear-gradient(90deg, #f1f5f9 25%, #e2e8f0 50%, #f1f5f9 75%);
          background-size: 200% 100%;
          animation: shimmer 1.5s infinite linear;
        }
        .pulse-soft {
          animation: pulse 2s infinite ease-in-out;
        }
        @keyframes pulse {
          0%, 100% { opacity: 0.6; }
          50% { opacity: 1; }
        }
      `}} />

      {/* Topbar/Header Skeleton */}
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '28px' }}>
        <div>
          <div style={{ height: '24px', width: '250px', borderRadius: '6px', marginBottom: '8px' }} className="skeleton-shimmer" />
          <div style={{ height: '14px', width: '150px', borderRadius: '4px' }} className="skeleton-shimmer" />
        </div>
        <div style={{ height: '36px', width: '120px', borderRadius: '10px' }} className="skeleton-shimmer" />
      </div>

      {/* KPI Cards Skeleton (5 Columns for RiskGuard Cards) */}
      <div className="riskguard-kpi-grid skeleton-margin">
        {[1, 2, 3, 4, 5].map((i) => (
          <div key={i} style={{ background: 'white', borderRadius: '16px', padding: '20px', border: '1px solid #e5e7eb', boxShadow: '0 1px 3px rgba(0,0,0,0.05)' }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: '16px' }}>
              <div style={{ height: '14px', width: '80px', borderRadius: '4px' }} className="skeleton-shimmer" />
              <div style={{ height: '32px', width: '32px', borderRadius: '8px' }} className="skeleton-shimmer" />
            </div>
            <div style={{ height: '28px', width: '90px', borderRadius: '6px', marginBottom: '8px' }} className="skeleton-shimmer" />
            <div style={{ height: '12px', width: '100px', borderRadius: '4px' }} className="skeleton-shimmer" />
          </div>
        ))}
      </div>

      {/* Tables Grid Skeleton */}
      <div className="riskguard-tables-grid skeleton-margin">
        {/* Table 1 Skeleton */}
        <div style={{ background: 'white', borderRadius: '16px', padding: '20px', border: '1px solid #e5e7eb' }}>
          <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: '20px' }}>
            <div style={{ height: '18px', width: '200px', borderRadius: '4px' }} className="skeleton-shimmer" />
            <div style={{ height: '14px', width: '60px', borderRadius: '4px' }} className="skeleton-shimmer" />
          </div>
          <div style={{ display: 'flex', flexDirection: 'column', gap: '16px' }}>
            {[1, 2, 3, 4].map((i) => (
              <div key={i} style={{ display: 'flex', gap: '16px', alignItems: 'center' }}>
                <div style={{ flex: 3, height: '16px', borderRadius: '4px' }} className="skeleton-shimmer" />
                <div style={{ flex: 1, height: '16px', borderRadius: '4px' }} className="skeleton-shimmer" />
                <div style={{ flex: 1, height: '16px', borderRadius: '4px' }} className="skeleton-shimmer" />
              </div>
            ))}
          </div>
        </div>

        {/* Table 2 Skeleton */}
        <div style={{ background: 'white', borderRadius: '16px', padding: '20px', border: '1px solid #e5e7eb' }}>
          <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: '20px' }}>
            <div style={{ height: '18px', width: '180px', borderRadius: '4px' }} className="skeleton-shimmer" />
            <div style={{ height: '14px', width: '60px', borderRadius: '4px' }} className="skeleton-shimmer" />
          </div>
          <div style={{ display: 'flex', flexDirection: 'column', gap: '16px' }}>
            {[1, 2, 3, 4].map((i) => (
              <div key={i} style={{ display: 'flex', gap: '16px', alignItems: 'center' }}>
                <div style={{ flex: 3, height: '16px', borderRadius: '4px' }} className="skeleton-shimmer" />
                <div style={{ flex: 1, height: '16px', borderRadius: '4px' }} className="skeleton-shimmer" />
                <div style={{ flex: 1, height: '16px', borderRadius: '4px' }} className="skeleton-shimmer" />
              </div>
            ))}
          </div>
        </div>
      </div>
    </div>
  );

  const criticalRevenue = data.revenueDrop.filter(r => r.risk_level === '🟥 CRITICAL').length;
  const warningRevenue = data.revenueDrop.filter(r => r.risk_level === '🟨 WARNING').length;
  const highRefundVal = data.returns.reduce((acc, curr) => acc + curr.refund_value, 0);
  const avgRefundRate = data.returns.length > 0 ? (data.returns.reduce((acc, curr) => acc + curr.refund_rate_pct, 0) / data.returns.length).toFixed(1) : 0;
  const totalRefundItems = data.returns.reduce((acc, curr) => acc + curr.total_refund, 0);

  // Dynamic variables for Strategic Risk Insights
  const topRefundProduct = data.returns.length > 0 ? [...data.returns].sort((a, b) => b.refund_value - a.refund_value)[0] : null;
  const topDropProduct = data.revenueDrop.length > 0 ? [...data.revenueDrop].sort((a, b) => b.decline_pct - a.decline_pct)[0] : null;

  const downloadRiskReport = () => {
    const doc = new jsPDF('p', 'mm', 'a4');
    const timestamp = new Date().toLocaleString('id-ID');

    // Helper: Add Title
    const addSectionTitle = (title: any, y: any) => {
      doc.setFontSize(14);
      doc.setTextColor(15, 23, 42); // slate-900
      doc.setFont('helvetica', 'bold');
      doc.text(title, 14, y);
      doc.setFont('helvetica', 'normal');
      doc.setFontSize(10);
      return y + 7;
    };

    // Header (Premium Style)
    doc.setFillColor(15, 23, 42); // Dark slate background
    doc.rect(0, 0, 210, 40, 'F');
    doc.setTextColor(255, 255, 255);
    doc.setFontSize(22);
    doc.setFont('helvetica', 'bold');
    doc.text('PROViO RiskGuard', 14, 20);
    doc.setFontSize(11);
    doc.setFont('helvetica', 'normal');
    doc.text('Strategic Risk Mitigation & Operational Supervision Report', 14, 28);
    doc.setFontSize(9);
    doc.text(`Generated: ${timestamp}`, 14, 34);

    // 1. Executive Summary
    let currentY = 55;
    currentY = addSectionTitle('1. Ringkasan Eksekutif (Executive Summary)', currentY);
    const summaryText = `Analisis performa risiko pada periode ini menunjukkan total potensi kerugian dari pengembalian dana (refund) mencapai Rp ${highRefundVal.toLocaleString()}, dengan rata-rata tingkat pengembalian SKU sebesar ${avgRefundRate}%. Terdapat ${criticalRevenue} produk yang berada dalam status risiko penurunan omzet KRITIS (CRITICAL) dan ${warningRevenue} produk dalam status WARNING. Pengawasan intensif diperlukan pada produk dengan tingkat retur tinggi untuk menjaga stabilitas profitabilitas.`;
    const splitSummary = doc.splitTextToSize(summaryText, 180);
    doc.text(splitSummary, 14, currentY);
    currentY += (splitSummary.length * 5) + 10;

    // 2. Metrik Risiko Utama (Key Risk Metrics)
    currentY = addSectionTitle('2. Metrik Risiko Utama (Key Risk Metrics)', currentY);
    const kpiTableData = [
      ['Kategori Risiko', 'Nilai', 'Evaluasi'],
      ['Risiko Revenue Kritis', `${criticalRevenue} Produk`, criticalRevenue > 0 ? 'Tindakan Segera' : 'Aman'],
      ['Peringatan Penurunan Revenue', `${warningRevenue} Produk`, warningRevenue > 0 ? 'Perlu Pengawasan' : 'Stabil'],
      ['Potensi Kerugian Refund', `Rp ${highRefundVal.toLocaleString()}`, highRefundVal > 5000000 ? 'Risiko Tinggi' : 'Normal'],
      ['Rata-rata Rasio Retur', `${avgRefundRate}%`, Number(avgRefundRate) > 5 ? 'Perlu Optimasi' : 'Sehat'],
      ['Total Barang Retur', `${totalRefundItems} Unit`, 'Volume Terpantau']
    ];

    autoTable(doc, {
      startY: currentY,
      head: [kpiTableData[0]],
      body: kpiTableData.slice(1),
      theme: 'grid',
      headStyles: { fillColor: [15, 23, 42], textColor: 255, fontStyle: 'bold' },
      styles: { fontSize: 9, cellPadding: 4 },
      margin: { left: 14 }
    });
    currentY = ((doc as any).lastAutoTable?.finalY ?? 40) + 15;

    // 3. Analisis Penurunan Omzet (Revenue Drop Analysis)
    if (currentY > 240) { doc.addPage(); currentY = 20; }
    currentY = addSectionTitle('3. Analisis Penurunan Omzet (Revenue Drop Analysis)', currentY);
    const revenueDropTable = [
      ['Product Name', 'Decline %', 'Market Rank %', 'Risk Level'],
      ...data.revenueDrop.slice(0, 10).map(r => [
        r.nama_produk.length > 50 ? r.nama_produk.substring(0, 50) + '...' : r.nama_produk,
        `${r.decline_pct}%`,
        `Top ${r.revenue_rank_pct}%`,
        r.risk_level.replace('🟥 ', '').replace('🟨 ', '')
      ])
    ];

    autoTable(doc, {
      startY: currentY,
      head: [revenueDropTable[0]],
      body: revenueDropTable.slice(1),
      theme: 'striped',
      headStyles: { fillColor: [239, 68, 68], textColor: 255 }, // red-500
      styles: { fontSize: 8 },
      margin: { left: 14 }
    });
    currentY = ((doc as any).lastAutoTable?.finalY ?? 40) + 15;

    // 4. Pemantauan Risiko Retur (Refund Risk Monitoring)
    if (currentY > 240) { doc.addPage(); currentY = 20; }
    currentY = addSectionTitle('4. Pemantauan Risiko Retur (Refund Risk Monitoring)', currentY);
    const returnsTable = [
      ['Product Name', 'Refund Value (IDR)', 'Refund Rate %', 'Status'],
      ...data.returns.slice(0, 10).map(r => [
        r.nama_produk.length > 50 ? r.nama_produk.substring(0, 50) + '...' : r.nama_produk,
        `Rp ${r.refund_value.toLocaleString()}`,
        `${r.refund_rate_pct}%`,
        r.refund_rate_pct > 10 ? 'Critical' : r.refund_rate_pct > 5 ? 'Warning' : 'Normal'
      ])
    ];

    autoTable(doc, {
      startY: currentY,
      head: [returnsTable[0]],
      body: returnsTable.slice(1),
      theme: 'grid',
      headStyles: { fillColor: [59, 130, 246], textColor: 255 }, // blue-500
      styles: { fontSize: 8 },
      margin: { left: 14 }
    });
    currentY = ((doc as any).lastAutoTable?.finalY ?? 40) + 15;

    // 5. Rekomendasi Tindakan (Actionable Recommendations)
    if (currentY > 240) { doc.addPage(); currentY = 20; }
    currentY = addSectionTitle('5. Rekomendasi Tindakan (Actionable Recommendations)', currentY);
    doc.setFont('helvetica', 'bold'); doc.text('Prioritas Tinggi:', 14, currentY); doc.setFont('helvetica', 'normal');
    currentY += 6;
    doc.text([
      `- Segera lakukan audit kualitas untuk SKU dengan tingkat retur > 10%.`,
      `- Review strategi penetapan harga dan kompetisi untuk ${criticalRevenue} produk dengan penurunan kritis.`,
      `- Pastikan stok aman untuk produk 'Top Market Rank' yang mengalami tren penurunan.`
    ], 18, currentY);
    currentY += 20;

    doc.setFont('helvetica', 'bold'); doc.text('Fokus Pengawasan:', 14, currentY); doc.setFont('helvetica', 'normal');
    currentY += 6;
    doc.text([
      `- Monitor status 'Warning' pada ${warningRevenue} produk agar tidak berlanjut ke tahap kritis.`,
      `- Optimasi biaya operasional pada barang dengan refund value tinggi (Total: Rp ${highRefundVal.toLocaleString()}).`
    ], 18, currentY);

    // Footer
    const pageCount = ((doc as any).internal.getNumberOfPages());
    for (let i = 1; i <= pageCount; i++) {
      doc.setPage(i);
      doc.setFontSize(8);
      doc.setTextColor(150);
      doc.text(`PROViO RiskGuard - Strategic Risk Management Report | Page ${i} of ${pageCount}`, 105, 285, { align: 'center' });
    }

    doc.save(`PROViO_RiskGuard_Executive_Report_${new Date().toISOString().split('T')[0]}.pdf`);
  };

  return (
    <>
      <Topbar title="PROViO RiskGuard™" subtitle="Mitigasi Risiko Strategis & Pengawasan Operasional" />

      <div className="db-content">

        <div className="riskguard-kpi-grid skeleton-margin">
          <div className="kpi-card">
            <div className="kpi-card-header">
              <span className="kpi-card-label">Risiko Revenue Kritis</span>
              <div className="kpi-card-icon" style={{ background: '#fee2e2', color: '#ef4444' }}>
                <IconTrendingDown />
              </div>
            </div>
            <div className="kpi-card-value">{criticalRevenue} <span style={{ fontSize: '14px' }}>Produk</span></div>
            <div className="kpi-card-period">Produk dengan penurunan omzet tajam</div>
          </div>

          <div className="kpi-card">
            <div className="kpi-card-header">
              <span className="kpi-card-label">Peringatan Penurunan Revenue</span>
              <div className="kpi-card-icon" style={{ background: '#fef3c7', color: '#d97706' }}>
                <IconAlert />
              </div>
            </div>
            <div className="kpi-card-value">{warningRevenue} <span style={{ fontSize: '14px' }}>Produk</span></div>
            <div className="kpi-card-period">Produk dalam fase penurunan moderat</div>
          </div>

          <div className="kpi-card">
            <div className="kpi-card-header">
              <span className="kpi-card-label">Potensi Kerugian Refund</span>
              <div className="kpi-card-icon" style={{ background: '#eff6ff', color: '#3b82f6' }}>
                <IconShield />
              </div>
            </div>
            <div className="kpi-card-value">Rp {(highRefundVal / 1000000).toFixed(1)}M</div>
            <div className="kpi-card-period">Total nilai barang yang dikembalikan</div>
          </div>

          <div className="kpi-card">
            <div className="kpi-card-header">
              <span className="kpi-card-label">Rata-rata Rasio Retur</span>
              <div className="kpi-card-icon" style={{ background: '#f5f3ff', color: '#8b5cf6' }}>
                <IconTrendingUp />
              </div>
            </div>
            <div className="kpi-card-value">{avgRefundRate}%</div>
            <div className="kpi-card-period">Rata-rata tingkat pengembalian SKU</div>
          </div>

          <div className="kpi-card" style={{ borderLeft: '4px solid #f43f5e' }}>
            <div className="kpi-card-header">
              <span className="kpi-card-label">Total Barang Retur</span>
              <div className="kpi-card-icon" style={{ background: '#ffe4e6', color: '#f43f5e' }}>
                <IconBox />
              </div>
            </div>
            <div className="kpi-card-value">{totalRefundItems} <span style={{ fontSize: '14px' }}>Unit</span></div>
            <div className="kpi-card-period">Total akumulasi kuantitas produk retur</div>
          </div>
        </div>

        <div className="riskguard-tables-grid">
          <div className="chart-card" style={{ padding: '0', overflow: 'hidden' }}>
            <div style={{ padding: '20px', borderBottom: '1px solid #f1f5f9', display: 'flex', justifyContent: 'space-between', alignItems: 'center', background: '#f8fafc' }}>
              <h3 style={{ fontSize: '16px', fontWeight: '800', margin: 0 }}>🚨 Penurunan Pendapatan Teratas (Kritis)</h3>
              <span style={{ fontSize: '11px', background: '#fee2e2', color: '#ef4444', padding: '4px 10px', borderRadius: '6px', fontWeight: '800' }}>URGENT</span>
            </div>
            <div className="riskguard-table-wrapper">
            <table className="stack-table sku-table">
              <thead>
                <tr>
                  <th style={{ paddingLeft: '24px' }}>Nama Produk</th>
                  <th style={{ textAlign: 'center' }}>Penurunan</th>
                  <th style={{ textAlign: 'center' }}>Peringkat Pasar</th>
                </tr>
              </thead>
              <tbody>
                {data.revenueDrop.slice(0, 8).map((r, i) => (
                  <tr key={i}>
                    <td style={{ paddingLeft: '24px' }}>
                      <div style={{ fontWeight: '700', color: '#1e293b', fontSize: '13px' }}>{r.nama_produk}</div>
                      <div style={{ fontSize: '11px', color: '#64748b' }}></div>
                    </td>
                    <td style={{ textAlign: 'center' }}>
                      <span style={{ fontWeight: '800', color: '#ef4444' }}>{r.decline_pct}%</span>
                    </td>
                    <td style={{ textAlign: 'center' }}>
                      <span style={{ fontSize: '12px', fontWeight: '600', color: '#64748b' }}>Top {r.revenue_rank_pct}%</span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            </div>
          </div>

          <div className="chart-card" style={{ padding: '0', overflow: 'hidden' }}>
            <div style={{ padding: '20px', borderBottom: '1px solid #f1f5f9', display: 'flex', justifyContent: 'space-between', alignItems: 'center', background: '#f8fafc' }}>
              <h3 style={{ fontSize: '16px', fontWeight: '800', margin: 0 }}>🛡️ Pemantauan Risiko Pengembalian Dana</h3>
              <span style={{ fontSize: '11px', background: '#eff6ff', color: '#3b82f6', padding: '4px 10px', borderRadius: '6px', fontWeight: '800' }}>STABLE</span>
            </div>
            <div className="riskguard-table-wrapper">
            <table className="stack-table sku-table">
              <thead>
                <tr>
                  <th style={{ paddingLeft: '24px' }}>Nama Produk</th>
                  <th style={{ textAlign: 'right' }}>Nilai Refund</th>
                  <th style={{ textAlign: 'center' }}>Rasio</th>
                </tr>
              </thead>
              <tbody>
                {data.returns.slice(0, 8).map((r, i) => (
                  <tr key={i}>
                    <td style={{ paddingLeft: '24px' }}>
                      <div style={{ fontWeight: '700', color: '#1e293b', fontSize: '13px' }}>{r.nama_produk}</div>
                    </td>
                    <td style={{ textAlign: 'right', fontWeight: '800', color: '#1e293b' }}>
                      Rp {r.refund_value.toLocaleString()}
                    </td>
                    <td style={{ textAlign: 'center' }}>
                      <span style={{
                        fontSize: '11px',
                        fontWeight: '800',
                        padding: '4px 8px',
                        background: r.refund_rate_pct > 10 ? '#fee2e2' : '#f1f5f9',
                        color: r.refund_rate_pct > 10 ? '#ef4444' : '#475569',
                        borderRadius: '6px'
                      }}>
                        {r.refund_rate_pct}%
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            </div>
          </div>
        </div>

        <div className="premium-card" style={{ padding: '40px', marginTop: '32px' }}>
          <div style={{ marginBottom: '32px' }}>
            <h3 className="section-title">RiskGuard™ Strategic Risk Insights</h3>
            <p className="section-desc">Rekomendasi mitigasi risiko strategis dan pengawasan operasional berbasis data.</p>
          </div>
          <div style={{ display: 'flex', flexDirection: 'column', gap: '24px' }}>
            {/* Insight 1: Revenue Drop Mitigation */}
            <div className="insight-item-min">
              <span style={{ color: '#ef4444', fontWeight: '800', fontSize: '12px' }}>01</span>
              <p style={{ fontSize: '14px', color: '#475569', lineHeight: '1.6' }}>
                <strong>Mitigasi Revenue Kritis:</strong> {criticalRevenue > 0 ? (
                  <>Terdapat <strong style={{ color: '#0f172a' }}>{criticalRevenue} produk</strong> dengan tingkat penurunan omzet kritis. Prioritaskan audit harga jual, ketersediaan stok fisik di gudang, dan tingkat visibilitas pencarian di platform.</>
                ) : (
                  <>Tidak ada produk dalam status penurunan omzet kritis saat ini. Performa penjualan dan daya saing pasar Anda berada dalam level yang sangat stabil.</>
                )}
              </p>
            </div>

            {/* Insight 2: Return Rate evaluation */}
            <div className="insight-item-min">
              <span style={{ color: '#f59e0b', fontWeight: '800', fontSize: '12px' }}>02</span>
              <p style={{ fontSize: '14px', color: '#475569', lineHeight: '1.6' }}>
                <strong>Evaluasi Retur Produk:</strong> {Number(avgRefundRate) > 5 ? (
                  <>Rata-rata tingkat pengembalian SKU mencapai <strong style={{ color: '#0f172a' }}>{avgRefundRate}%</strong> dengan total potensi kerugian <strong style={{ color: '#ef4444' }}>Rp {highRefundVal.toLocaleString()}</strong>. Segera lakukan inspeksi kontrol kualitas material fisik atau kemasan paket pengiriman.</>
                ) : (
                  <>Tingkat pengembalian produk Anda sangat sehat (<strong style={{ color: '#10b981' }}>{avgRefundRate}%</strong>). Pertahankan kualitas standar kelayakan produk Anda untuk meminimalkan klaim pengembalian dana.</>
                )}
              </p>
            </div>

            {/* Insight 3: Worst Performance Action Plan */}
            <div className="insight-item-min">
              <span style={{ color: '#3b82f6', fontWeight: '800', fontSize: '12px' }}>03</span>
              <p style={{ fontSize: '14px', color: '#475569', lineHeight: '1.6' }}>
                <strong>Rencana Tindakan SKU:</strong> {topRefundProduct ? (
                  <>Produk <strong style={{ color: '#0f172a' }}>{topRefundProduct.nama_produk}</strong> terdeteksi sebagai kontributor refund terbesar dengan total kerugian <strong style={{ color: '#ef4444' }}>Rp {topRefundProduct.refund_value.toLocaleString()}</strong>. Pertimbangkan audit kesesuaian deskripsi produk dan ulasan pelanggan untuk mencegah retur berulang.</>
                ) : topDropProduct ? (
                  <>Produk <strong style={{ color: '#0f172a' }}>{topDropProduct.nama_produk}</strong> mengalami penurunan omzet terdalam sebesar <strong style={{ color: '#ef4444' }}>{topDropProduct.decline_pct}%</strong>. Lakukan evaluasi harga pesaing dan tinjau ulang strategi pemasaran digital.</>
                ) : (
                  <>Seluruh SKU beroperasi dalam batas toleransi risiko yang aman. Terus pantau ulasan kepuasan pelanggan secara berkala.</>
                )}
              </p>
            </div>
          </div>
        </div>

        <style jsx>{`
        .db-loader {
          width: 32px;
          height: 32px;
          border: 3px solid #e2e8f0;
          border-top-color: #6366f1;
          border-radius: 50%;
          animation: spin 1s linear infinite;
          margin: 0 auto;
        }
        @keyframes spin { to { transform: rotate(360deg); } }
        
        .premium-card { background: white; border-radius: 16px; border: 1px solid #f1f5f9; transition: all 0.2s; position: relative; }
        .premium-card:hover { border-color: #cbd5e1; box-shadow: 0 4px 6px -1px rgba(0,0,0,0.05); }
        .section-title { font-size: 18px; font-weight: 800; color: #1e293b; margin: 0; }
        .section-desc { font-size: 13px; color: #64748b; margin: 4px 0 0 0; line-height: 1.5; }
        .insight-item-min { display: flex; gap: 16px; align-items: flex-start; }

        .riskguard-kpi-grid {
          display: grid;
          grid-template-columns: repeat(5, 1fr);
          gap: 20px;
        }
        .skeleton-margin {
          margin-bottom: 32px;
        }
        .riskguard-tables-grid {
          display: grid;
          grid-template-columns: 1.2fr 1fr;
          gap: 24px;
        }
        .riskguard-table-wrapper {
          overflow-x: auto;
        }

        /* Responsive Breakpoints */
        @media (max-width: 1200px) {
          .riskguard-kpi-grid {
            grid-template-columns: repeat(3, 1fr);
          }
          .riskguard-tables-grid {
            grid-template-columns: 1fr;
          }
        }
        @media (max-width: 768px) {
          .riskguard-kpi-grid {
            grid-template-columns: 1fr;
          }
        }
      `}</style>
      </div>
    </>
  );
}
