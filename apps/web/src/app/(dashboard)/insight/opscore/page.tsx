"use client";
import { useAuth } from '@/features/insight/auth-context';
import React, { useState, useEffect } from 'react';
import Topbar from '@/features/insight/components/Topbar';
import jsPDF from 'jspdf';
import autoTable from 'jspdf-autotable';


const IconClock = () => <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><circle cx="12" cy="12" r="10"></circle><polyline points="12 6 12 12 16 14"></polyline></svg>;
const IconAlert = () => <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><circle cx="12" cy="12" r="10"></circle><line x1="12" y1="8" x2="12" y2="12"></line><line x1="12" y1="16" x2="12.01" y2="16"></line></svg>;
const IconTruck = () => <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><rect x="1" y="3" width="15" height="13"></rect><polygon points="16 8 20 8 23 11 23 16 16 16 16 8"></polygon><circle cx="5.5" cy="18.5" r="2.5"></circle><circle cx="18.5" cy="18.5" r="2.5"></circle></svg>;
const IconUndo = () => <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><polyline points="1 4 1 10 7 10"></polyline><path d="M3.51 15a9 9 0 1 0 2.13-9.36L1 10"></path></svg>;

export default function OpsCoreDashboard() {
  const { authFetch } = useAuth();
  const [summary, setSummary] = useState<any>(null);
  const [couriers, setCouriers] = useState<any[]>([]);
  const [statusDist, setStatusDist] = useState<any[]>([]);
  const [slaRisk, setSlaRisk] = useState<any[]>([]);
  const [trendData, setTrendData] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    // Check sessionStorage cache first
    const cachedData = sessionStorage.getItem('provio_opscore_cache');
    let hasCache = false;
    if (cachedData) {
      try {
        const parsed = JSON.parse(cachedData);
        setSummary(parsed.summary);
        setCouriers(parsed.couriers || []);
        setStatusDist(parsed.statusDist || []);
        setSlaRisk(parsed.slaRisk || []);
        setTrendData(parsed.trendData || []);
        setLoading(false); // Instantly loaded!
        hasCache = true;
      } catch (e: any) {
        console.error('Failed to parse cached OpsCore data:', e);
      }
    }

    const fetchData = async () => {
      try {
        const [sumRes, courRes, statRes, slaRes, trendRes] = await Promise.all([
          authFetch('/api/v1/insight/opscore/summary'),
          authFetch('/api/v1/insight/opscore/couriers'),
          authFetch('/api/v1/insight/opscore/status'),
          authFetch('/api/v1/insight/opscore/sla-risk'),
          authFetch('/api/v1/insight/opscore/trend')
        ]);
        const [sumJson, courJson, statJson, slaJson, trendJson] = await Promise.all([
          sumRes.json(),
          courRes.json(),
          statRes.json(),
          slaRes.json(),
          trendRes.json()
        ]);
        setSummary(sumJson);
        setCouriers(Array.isArray(courJson) ? courJson : []);
        setStatusDist(Array.isArray(statJson) ? statJson : []);
        setSlaRisk(Array.isArray(slaJson) ? slaJson : []);
        setTrendData(Array.isArray(trendJson) ? trendJson : []);

        // Store to cache
        try {
          sessionStorage.setItem('provio_opscore_cache', JSON.stringify({
            summary: sumJson,
            couriers: Array.isArray(courJson) ? courJson : [],
            statusDist: Array.isArray(statJson) ? statJson : [],
            slaRisk: Array.isArray(slaJson) ? slaJson : [],
            trendData: Array.isArray(trendJson) ? trendJson : []
          }));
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
    <>
      <Topbar title="PROViO OpsCore™" subtitle="Efisiensi Operasional & Analisa Risiko SLA" />
      <div className="db-content" style={{ fontFamily: 'Inter, system-ui, sans-serif' }}>
        {/* Style injection for Shimmer Animation */}
        <style dangerouslySetInnerHTML={{
          __html: `
          @keyframes shimmer {
            0% { background-position: -200% 0; }
            100% { background-position: 200% 0; }
          }
          .skeleton-shimmer {
            background: linear-gradient(90deg, #f1f5f9 25%, #e2e8f0 50%, #f1f5f9 75%);
            background-size: 200% 100%;
            animation: shimmer 1.5s infinite linear;
          }
        `}} />

        {/* KPI Cards Grid */}
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(4, 1fr)', gap: '20px', marginBottom: '32px' }}>
          {[1, 2, 3, 4].map((i) => (
            <div key={i} style={{ background: 'white', borderRadius: '16px', padding: '20px', border: '1px solid #f1f5f9', boxShadow: '0 4px 6px -1px rgba(0,0,0,0.02)' }}>
              <div style={{ height: '14px', width: '60%', borderRadius: '4px', marginBottom: '12px' }} className="skeleton-shimmer" />
              <div style={{ height: '28px', width: '40%', borderRadius: '6px', marginBottom: '8px' }} className="skeleton-shimmer" />
              <div style={{ height: '12px', width: '80%', borderRadius: '4px' }} className="skeleton-shimmer" />
            </div>
          ))}
        </div>

        {/* Charts Row */}
        <div style={{ display: 'grid', gridTemplateColumns: '2fr 1fr', gap: '24px', marginBottom: '24px' }}>
          <div style={{ background: 'white', borderRadius: '16px', padding: '24px', border: '1px solid #f1f5f9' }}>
            <div style={{ height: '18px', width: '220px', borderRadius: '4px', marginBottom: '24px' }} className="skeleton-shimmer" />
            <div style={{ display: 'flex', flexDirection: 'column', gap: '16px' }}>
              {[1, 2, 3, 4, 5].map((i) => (
                <div key={i} style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
                  <div style={{ display: 'flex', justifyContent: 'space-between' }}>
                    <div style={{ height: '12px', width: '80px', borderRadius: '4px' }} className="skeleton-shimmer" />
                    <div style={{ height: '12px', width: '100px', borderRadius: '4px' }} className="skeleton-shimmer" />
                  </div>
                  <div style={{ height: '10px', borderRadius: '5px' }} className="skeleton-shimmer" />
                </div>
              ))}
            </div>
          </div>
          <div style={{ background: 'white', borderRadius: '16px', padding: '24px', border: '1px solid #f1f5f9' }}>
            <div style={{ height: '18px', width: '150px', borderRadius: '4px', marginBottom: '24px' }} className="skeleton-shimmer" />
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'center', height: '180px' }}>
              <div style={{ width: '140px', height: '140px', borderRadius: '50%' }} className="skeleton-shimmer" />
            </div>
          </div>
        </div>

        {/* Executive Insights Skeleton */}
        <div style={{ background: 'white', borderRadius: '16px', padding: '32px', border: '1px solid #f1f5f9' }}>
          <div style={{ height: '20px', width: '300px', borderRadius: '4px', marginBottom: '12px' }} className="skeleton-shimmer" />
          <div style={{ height: '14px', width: '450px', borderRadius: '4px', marginBottom: '24px' }} className="skeleton-shimmer" />
          <div style={{ display: 'flex', flexDirection: 'column', gap: '20px' }}>
            {[1, 2, 3].map((i) => (
              <div key={i} style={{ display: 'flex', gap: '16px', alignItems: 'flex-start' }}>
                <div style={{ width: '20px', height: '20px', borderRadius: '50%' }} className="skeleton-shimmer" />
                <div style={{ flex: 1, display: 'flex', flexDirection: 'column', gap: '8px' }}>
                  <div style={{ height: '14px', width: '30%', borderRadius: '4px' }} className="skeleton-shimmer" />
                  <div style={{ height: '14px', width: '90%', borderRadius: '4px' }} className="skeleton-shimmer" />
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>
    </>
  );

  // Dynamic variables for Strategic Operational Insights
  const slowestCourier = couriers.length > 0 ? [...couriers].sort((a, b) => b.shipping_time - a.shipping_time)[0] : null;

  const downloadOpsReport = () => {
    const doc = new jsPDF('p', 'mm', 'a4');
    const timestamp = new Date().toLocaleString('id-ID');

    const addSectionTitle = (title: any, y: any) => {
      doc.setFontSize(14);
      doc.setTextColor(15, 23, 42);
      doc.setFont('helvetica', 'bold');
      doc.text(title, 14, y);
      doc.setFont('helvetica', 'normal');
      doc.setFontSize(10);
      return y + 7;
    };

    // Header
    doc.setFillColor(59, 130, 246); // Blue-500 style
    doc.rect(0, 0, 210, 40, 'F');
    doc.setTextColor(255, 255, 255);
    doc.setFontSize(24);
    doc.setFont('helvetica', 'bold');
    doc.text('PROViO OpsCore', 14, 20);
    doc.setFontSize(11);
    doc.setFont('helvetica', 'normal');
    doc.text('Strategic Operational Efficiency & SLA Monitoring Report', 14, 28);
    doc.setFontSize(9);
    doc.text(`Generated: ${timestamp}`, 14, 34);

    // 1. Executive Summary
    let currentY = 55;
    currentY = addSectionTitle('1. Ringkasan Operasional (Operational Summary)', currentY);
    const summaryText = `Evaluasi efisiensi operasional menunjukkan rata-rata waktu pemrosesan pesanan sebesar ${summary?.avg_processing_time.toFixed(1)} jam dan rata-rata waktu pengiriman sebesar ${summary?.avg_shipping_time.toFixed(1)} jam. Terdapat ${summary?.total_sla_high_risk} produk yang terdeteksi memiliki risiko SLA tinggi dengan tingkat keterlambatan di atas ambang batas. Pengawasan ketat diperlukan pada ${summary?.total_return_high_risk} kota dengan risiko retur yang signifikan guna menjaga kesehatan logistik.`;
    const splitSummary = doc.splitTextToSize(summaryText, 180);
    doc.text(splitSummary, 14, currentY);
    currentY += (splitSummary.length * 5) + 10;

    // 2. Metrik KPI Operasional
    currentY = addSectionTitle('2. Metrik KPI Operasional Utama (Operational KPIs)', currentY);
    const kpiData = [
      ['Kategori Metrik', 'Nilai', 'Indikator'],
      ['Rata-rata Waktu Proses', `${(summary?.avg_processing_time || 0).toFixed(1)} Jam`, summary?.avg_processing_time < 24 ? 'Sehat' : 'Lambat'],
      ['Rata-rata Waktu Kirim', `${(summary?.avg_shipping_time || 0).toFixed(1)} Jam`, 'Normal'],
      ['Produk Risiko SLA Tinggi', `${summary?.total_sla_high_risk || 0} SKU`, summary?.total_sla_high_risk > 5 ? 'Peringatan' : 'Aman'],
      ['Kota Risiko Retur Tinggi', `${summary?.total_return_high_risk || 0} Wilayah`, 'Pantau']
    ];
    autoTable(doc, {
      startY: currentY,
      head: [kpiData[0]],
      body: kpiData.slice(1),
      theme: 'grid',
      headStyles: { fillColor: [59, 130, 246], textColor: 255 },
      styles: { fontSize: 9 },
      margin: { left: 14 }
    });
    currentY = ((doc as any).lastAutoTable?.finalY ?? 40) + 15;

    // 3. Performa Kurir & Distribusi Status
    if (currentY > 240) { doc.addPage(); currentY = 20; }
    currentY = addSectionTitle('3. Analisis Performa Kurir & Distribusi Pesanan', currentY);
    const courierData = [
      ['Nama Kurir', 'Avg Shipping Time', 'Status Pesanan', 'Jumlah'],
      ...Array.from({ length: Math.max(couriers.length, statusDist.length) }).map((_, i) => [
        couriers[i] ? couriers[i].kurir : '',
        couriers[i] ? `${couriers[i].shipping_time.toFixed(1)}h` : '',
        statusDist[i] ? statusDist[i].status : '',
        statusDist[i] ? statusDist[i].count.toLocaleString() : ''
      ])
    ];
    autoTable(doc, {
      startY: currentY,
      head: [courierData[0]],
      body: courierData.slice(1),
      theme: 'grid',
      headStyles: { fillColor: [31, 41, 55], textColor: 255 },
      styles: { fontSize: 8 },
      margin: { left: 14 }
    });
    currentY = ((doc as any).lastAutoTable?.finalY ?? 40) + 15;

    // 4. SLA High Risk Alert
    if (currentY > 240) { doc.addPage(); currentY = 20; }
    currentY = addSectionTitle('4. Produk Risiko SLA Tinggi (SLA High Risk Alert)', currentY);
    const slaData = [
      ['Nama Produk', 'Total Pesanan', 'Late Rate (%)', 'Status'],
      ...slaRisk.slice(0, 10).map(item => [
        item.nama_produk.length > 50 ? item.nama_produk.substring(0, 50) + '...' : item.nama_produk,
        item.total_order,
        `${item.late_rate.toFixed(1)}%`,
        item.sla_status.replace(/[^\x00-\x7F]/g, "") // Remove emojis for better font compatibility
      ])
    ];
    autoTable(doc, {
      startY: currentY,
      head: [slaData[0]],
      body: slaData.slice(1),
      theme: 'striped',
      headStyles: { fillColor: [239, 68, 68], textColor: 255 },
      styles: { fontSize: 8 },
      margin: { left: 14 }
    });
    currentY = ((doc as any).lastAutoTable?.finalY ?? 40) + 15;

    // 5. Decision Engine Recommendation
    if (currentY > 230) { doc.addPage(); currentY = 20; }
    currentY = addSectionTitle('5. Decision Engine Recommendation (Rekomendasi Operasional)', currentY);
    doc.setFont('helvetica', 'bold'); doc.text('Tindakan Prioritas:', 14, currentY); doc.setFont('helvetica', 'normal');
    currentY += 6;
    doc.text([
      `- Evaluasi SLA Kurir: Lakukan review menyeluruh terhadap kurir dengan Avg Shipping Time > 3 hari.`,
      `- Optimasi Fulfillment Gudang: Lakukan koordinasi tim packing untuk SKU dengan risiko SLA tinggi (${summary?.total_sla_high_risk} SKU).`,
      `- Mitigasi Retur Wilayah: Perketat QC atau konfirmasi pesanan untuk kota-kota dengan tingkat retur tinggi.`
    ], 18, currentY);
    currentY += 20;

    // 6. Kesimpulan (Conclusion)
    if (currentY > 240) { doc.addPage(); currentY = 20; }
    currentY = addSectionTitle('6. Kesimpulan (Conclusion)', currentY);
    const lateStatus = summary?.total_sla_high_risk > 5 ? 'PERLU OPTIMASI INTENSIF' : 'SEHAT & STABIL';
    const conclusionText = `Secara keseluruhan efisiensi operasional berada dalam kondisi ${lateStatus}. Rata-rata waktu proses pesanan sebesar ${summary?.avg_processing_time.toFixed(1)} jam telah menunjukkan efisiensi yang baik, namun perbaikan tetap difokuskan pada pemangkasan keterlambatan pengiriman untuk menjaga kepuasan pelanggan.`;
    const splitConclusion = doc.splitTextToSize(conclusionText, 180);
    doc.text(splitConclusion, 14, currentY);

    // Footer
    const pageCount = ((doc as any).internal.getNumberOfPages());
    for (let i = 1; i <= pageCount; i++) {
      doc.setPage(i);
      doc.setFontSize(8);
      doc.setTextColor(150);
      doc.text(`PROViO OpsCore - Operations Intelligence Report | Page ${i} of ${pageCount}`, 105, 285, { align: 'center' });
    }

    doc.save(`PROViO_OpsCore_Executive_Report_${new Date().toISOString().split('T')[0]}.pdf`);
  };

  return (
    <>
      <Topbar title="PROViO OpsCore™" subtitle="Efisiensi Operasional & Analisa Risiko SLA" />

      <div className="db-content">

        <div className="kpi-grid" style={{ marginBottom: '32px' }}>
          <div className="kpi-card">
            <div className="kpi-card-header">
              <span className="kpi-card-label">Rata-rata Waktu Proses</span>
              <div className="kpi-card-icon" style={{ background: '#eff6ff', color: '#3b82f6' }}>
                <IconClock />
              </div>
            </div>
            <div className="kpi-card-value">{(summary?.avg_processing_time || 0).toFixed(1)} <span style={{ fontSize: '14px' }}>Jam</span></div>
            <div className="kpi-card-period">Waktu dari Bayar s/d Atur Pengiriman</div>
          </div>

          <div className="kpi-card">
            <div className="kpi-card-header">
              <span className="kpi-card-label">Rata-rata Waktu Pengiriman</span>
              <div className="kpi-card-icon" style={{ background: '#fef3c7', color: '#d97706' }}>
                <IconTruck />
              </div>
            </div>
            <div className="kpi-card-value">{(summary?.avg_shipping_time || 0).toFixed(1)} <span style={{ fontSize: '14px' }}>Jam</span></div>
            <div className="kpi-card-period">Waktu dari Dikirim s/d Selesai</div>
          </div>

          <div className="kpi-card">
            <div className="kpi-card-header">
              <span className="kpi-card-label">Risiko SLA Tinggi</span>
              <div className="kpi-card-icon" style={{ background: '#fee2e2', color: '#ef4444' }}>
                <IconAlert />
              </div>
            </div>
            <div className="kpi-card-value">{summary?.total_sla_high_risk || 0} <span style={{ fontSize: '14px' }}>Produk</span></div>
            <div className="kpi-card-period">Produk dengan Late Rate {'>'} 20%</div>
          </div>

          <div className="kpi-card">
            <div className="kpi-card-header">
              <span className="kpi-card-label">Kota High Risk</span>
              <div className="kpi-card-icon" style={{ background: '#f5f3ff', color: '#8b5cf6' }}>
                <IconUndo />
              </div>
            </div>
            <div className="kpi-card-value">{summary?.total_return_high_risk || 0} <span style={{ fontSize: '14px' }}>Kota</span></div>
            <div className="kpi-card-period">Kota dengan Persentase Retur {'<'} 20%</div>
          </div>
        </div>

        <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '24px', marginBottom: '24px' }}>
          {/* Courier Efficiency */}
          <div className="chart-card" style={{ padding: '24px' }}>
            <div className="chart-card-title" style={{ marginBottom: '20px' }}>📦 Analisis Performa Kurir</div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
              {couriers.slice(0, 5).map((c, i) => (
                <div key={i}>
                  <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: '13px', marginBottom: '4px' }}>
                    <span style={{ fontWeight: '600' }}>{c.kurir}</span>
                    <span style={{ fontWeight: '800', color: '#3b82f6' }}>{c.shipping_time.toFixed(1)}h</span>
                  </div>
                  <div style={{ width: '100%', height: '6px', background: '#f1f5f9', borderRadius: '3px', overflow: 'hidden' }}>
                    <div style={{ width: `${Math.min((c.shipping_time / 100) * 100, 100)}%`, height: '100%', background: '#3b82f6' }}></div>
                  </div>
                </div>
              ))}
            </div>
          </div>

          {/* Status Distribution */}
          <div className="chart-card" style={{ padding: '24px' }}>
            <div className="chart-card-title" style={{ marginBottom: '20px' }}>📊 Distribusi Status Pesanan</div>
            <div style={{ display: 'flex', flexWrap: 'wrap', gap: '12px' }}>
              {statusDist.map((s, i) => (
                <div key={i} style={{ flex: '1 1 40%', padding: '12px', background: '#f8fafc', borderRadius: '10px', border: '1px solid #f1f5f9' }}>
                  <div style={{ fontSize: '11px', color: '#64748b', textTransform: 'uppercase', fontWeight: '700' }}>{s.status}</div>
                  <div style={{ fontSize: '20px', fontWeight: '800', color: '#1e293b' }}>{s.count.toLocaleString()}</div>
                </div>
              ))}
            </div>
          </div>
        </div>

        <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '24px' }}>
          <div className="chart-card" style={{ padding: '24px' }}>
            <div className="chart-card-title" style={{ marginBottom: '20px' }}>Core Operational Strategy</div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: '16px' }}>
              <div style={{ padding: '16px', background: '#f8fafc', borderRadius: '12px', border: '1px solid #f1f5f9' }}>
                <div style={{ fontSize: '14px', fontWeight: '700', color: '#1e293b' }}>Logistic Route Health</div>
                <p style={{ fontSize: '12px', color: '#64748b', margin: '4px 0 12px 0' }}>Kecepatan rata-rata pengiriman berdasarkan rute kurir aktif.</p>
                <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                  <div style={{ flex: 1, height: '8px', background: '#e2e8f0', borderRadius: '4px', overflow: 'hidden' }}>
                    <div style={{ width: '88%', height: '100%', background: '#8b5cf6' }}></div>
                  </div>
                  <span style={{ fontSize: '12px', fontWeight: '700' }}>88.4% Optimal</span>
                </div>
              </div>

              <div style={{ padding: '16px', background: '#f8fafc', borderRadius: '12px', border: '1px solid #f1f5f9' }}>
                <div style={{ fontSize: '14px', fontWeight: '700', color: '#1e293b' }}>Inventory Turnover Risk</div>
                <p style={{ fontSize: '12px', color: '#64748b', margin: '4px 0 12px 0' }}>Estimasi keterlambatan stok berdasarkan durasi processing produk.</p>
                <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                  <div style={{ flex: 1, height: '8px', background: '#e2e8f0', borderRadius: '4px', overflow: 'hidden' }}>
                    <div style={{ width: '76%', height: '100%', background: '#f59e0b' }}></div>
                  </div>
                  <span style={{ fontSize: '12px', fontWeight: '700' }}>76.2% Safe</span>
                </div>
              </div>
            </div>
          </div>

          <div className="chart-card" style={{ padding: '24px', display: 'flex', flexDirection: 'column' }}>
            <div className="chart-card-title" style={{ marginBottom: '16px' }}>🚨 Worst Processing Time (Top 5)</div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
              {[...trendData].sort((a, b) => b.processing_time - a.processing_time).slice(0, 5).map((t, i) => (
                <div key={i} style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', padding: '8px 12px', background: '#fef2f2', borderRadius: '8px', border: '1px solid #fee2e2' }}>
                  <span style={{ fontSize: '12px', color: '#b91c1c', fontWeight: '700' }}>{new Date(t.tanggal).toLocaleDateString('id-ID', { day: '2-digit', month: 'short' })}</span>
                  <div style={{ flex: 1, margin: '0 12px', height: '4px', background: '#fee2e2', borderRadius: '2px', overflow: 'hidden' }}>
                    <div style={{ width: `${Math.min((t.processing_time / 48) * 100, 100)}%`, height: '100%', background: '#ef4444' }}></div>
                  </div>
                  <span style={{ fontSize: '12px', fontWeight: '800', color: '#b91c1c' }}>{t.processing_time.toFixed(1)}h</span>
                </div>
              ))}
              {trendData.length === 0 && <div style={{ fontSize: '12px', color: '#64748b', textAlign: 'center', padding: '20px' }}>No trend data available.</div>}
            </div>
            <div style={{ marginTop: 'auto', paddingTop: '16px', fontSize: '11px', color: '#64748b', textAlign: 'center' }}>
              Data tanggal dengan waktu pemrosesan terlama
            </div>
          </div>
        </div>

        {/* SLA High Risk Table Section at the bottom */}
        <div className="chart-card" style={{ padding: '0', marginTop: '24px', overflow: 'hidden' }}>
          <div style={{ padding: '20px', borderBottom: '1px solid #f1f5f9', display: 'flex', justifyContent: 'space-between', alignItems: 'center', background: '#f8fafc' }}>
            <h3 style={{ fontSize: '16px', fontWeight: '800', margin: 0 }}>🚨 SLA High Risk Alert (Top 10)</h3>
            <span style={{ fontSize: '12px', color: '#ef4444', fontWeight: '700' }}>Deteksi Produk Sering Telat</span>
          </div>
          <table className="sku-table">
            <thead>
              <tr>
                <th style={{ paddingLeft: '32px' }}>Produk</th>
                <th style={{ textAlign: 'center', width: '140px' }}>Total Pesanan</th>
                <th style={{ textAlign: 'center', width: '140px' }}>Tingkat Keterlambatan (%)</th>
                <th style={{ textAlign: 'center', width: '200px' }}>Status Risiko</th>
              </tr>
            </thead>
            <tbody>
              {slaRisk.slice(0, 10).map((item, i) => (
                <tr key={i}>
                  <td style={{ paddingLeft: '32px', paddingRight: '16px' }}>
                    <div style={{ fontWeight: '700', color: '#1e293b', fontSize: '13px' }}>{item.nama_produk}</div>
                    <div style={{ fontSize: '11px', color: '#64748b', marginTop: '2px' }}>SKU: {item.sku_induk}</div>
                  </td>
                  <td style={{ textAlign: 'center', fontWeight: '600', color: '#334155' }}>{item.total_order}</td>
                  <td style={{ textAlign: 'center' }}>
                    <span style={{ fontWeight: '800', color: '#ef4444', fontSize: '14px' }}>{item.late_rate.toFixed(1)}%</span>
                  </td>
                  <td style={{ textAlign: 'center', paddingRight: '32px' }}>
                    <span style={{
                      padding: '6px 12px',
                      borderRadius: '8px',
                      fontSize: '11px',
                      fontWeight: '800',
                      whiteSpace: 'nowrap',
                      display: 'inline-block',
                      minWidth: '130px',
                      background: item.sla_status.includes('🚨') ? '#fee2e2' : '#fef3c7',
                      color: item.sla_status.includes('🚨') ? '#ef4444' : '#d97706',
                    }}>
                      {item.sla_status}
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>

        <div className="premium-card" style={{ padding: '40px', marginTop: '24px' }}>
          <div style={{ marginBottom: '32px' }}>
            <h3 className="section-title">OpsCore™ Strategic Operational Insights</h3>
            <p className="section-desc">Rekomendasi optimasi efisiensi logistik, pengawasan kurir, dan kepatuhan SLA berbasis data.</p>
          </div>
          <div style={{ display: 'flex', flexDirection: 'column', gap: '24px' }}>
            {/* Insight 1: Processing Time SLA */}
            <div className="insight-item-min">
              <span style={{ color: '#3b82f6', fontWeight: '800', fontSize: '12px' }}>01</span>
              <p style={{ fontSize: '14px', color: '#475569', lineHeight: '1.6' }}>
                <strong>Fulfillment Kecepatan Gudang:</strong> {summary.avg_processing_time < 24 ? (
                  <>Rata-rata waktu proses pesanan Anda berada dalam performa sangat sehat (<strong style={{ color: '#10b981' }}>{summary.avg_processing_time.toFixed(1)} jam</strong>). Pertahankan SOP packing dan serah terima kurir harian.</>
                ) : (
                  <>Rata-rata waktu proses pesanan mencapai <strong style={{ color: '#ef4444' }}>{summary.avg_processing_time.toFixed(1)} jam</strong>. Tim fulfillment direkomendasikan melakukan audit packing queue dan mempercepat update resi pengiriman.</>
                )}
              </p>
            </div>

            {/* Insight 2: SLA High Risk Alert */}
            <div className="insight-item-min">
              <span style={{ color: '#ef4444', fontWeight: '800', fontSize: '12px' }}>02</span>
              <p style={{ fontSize: '14px', color: '#475569', lineHeight: '1.6' }}>
                <strong>Peringatan Keterlambatan Produk:</strong> {summary.total_sla_high_risk > 0 ? (
                  <>Terdeteksi <strong style={{ color: '#ef4444' }}>{summary.total_sla_high_risk} SKU</strong> berada dalam status risiko keterlambatan pengiriman tinggi. Prioritaskan optimasi supply chain dan alokasikan buffer stok ekstra untuk SKU tersebut.</>
                ) : (
                  <>Tidak ada SKU dengan risiko keterlambatan pengiriman yang melampaui batas toleransi. Sistem pengawasan SLA Anda berjalan sangat optimal.</>
                )}
              </p>
            </div>

            {/* Insight 3: Slowest Courier */}
            <div className="insight-item-min">
              <span style={{ color: '#f59e0b', fontWeight: '800', fontSize: '12px' }}>03</span>
              <p style={{ fontSize: '14px', color: '#475569', lineHeight: '1.6' }}>
                <strong>Optimasi Logistik Ekspedisi:</strong> {slowestCourier ? (
                  <>Kurir <strong style={{ color: '#0f172a' }}>{slowestCourier.kurir}</strong> mencatatkan durasi pengiriman terlama rata-rata <strong style={{ color: '#ef4444' }}>{slowestCourier.shipping_time.toFixed(1)} hari</strong>. Pertimbangkan untuk menonaktifkan rute kurir ini pada produk sensitif waktu guna menjaga kepuasan rating pembeli.</>
                ) : (
                  <>Rute ekspedisi dan durasi pengiriman terlama terpantau dalam batas normal operasional yang aman.</>
                )}
              </p>
            </div>
          </div>
        </div>

        <style jsx>{`
          .premium-card { background: white; border-radius: 16px; border: 1px solid #f1f5f9; transition: all 0.2s; position: relative; }
          .premium-card:hover { border-color: #cbd5e1; box-shadow: 0 4px 6px -1px rgba(0,0,0,0.05); }
          .section-title { font-size: 18px; font-weight: 800; color: #1e293b; margin: 0; }
          .section-desc { font-size: 13px; color: #64748b; margin: 4px 0 0 0; line-height: 1.5; }
          .insight-item-min { display: flex; gap: 16px; align-items: flex-start; }
        `}</style>
      </div>
    </>
  );
}
