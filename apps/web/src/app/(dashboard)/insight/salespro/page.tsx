"use client";
import { useAuth } from '@/features/insight/auth-context';

import React, { useState, useEffect } from 'react';
import Link from 'next/link';
import Topbar from '@/features/insight/components/Topbar';
import jsPDF from 'jspdf';
import autoTable from 'jspdf-autotable';


export default function SalesProPage() {
  const { authFetch } = useAuth();
  const [data, setData] = useState<any>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<any>(null);

  // Pagination states
  const [pages, setPages] = useState<Record<string, number>>({
    movingInduk: 1,
    movingVariasi: 1,
    terlaris: 1,
    performaInduk: 1,
    performaVariasi: 1
  });
  const itemsPerPage = 10;

  // Sorting states
  const [sortConfig, setSortConfig] = useState<Record<string, { key: string; direction: string }>>({
    movingInduk: { key: 'velocity_score', direction: 'asc' },
    movingVariasi: { key: 'velocity_score', direction: 'asc' },
    terlaris: { key: 'revenue', direction: 'desc' },
    rangeHarga: { key: 'revenue', direction: 'desc' },
    performaInduk: { key: 'revenue', direction: 'desc' },
    performaVariasi: { key: 'revenue', direction: 'desc' }
  });

  const [revenueByCity, setRevenueByCity] = useState<any[]>([]);
  const [aovRange, setAovRange] = useState<any[]>([]);

  useEffect(() => {
    let cancelled = false;
    const fetchData = async () => {
      try {
        const [resDash, resCity, resAov] = await Promise.all([
          authFetch('/api/v1/insight/salespro/dashboard'),
          authFetch('/api/v1/insight/salespro/revenue-by-city'),
          authFetch('/api/v1/insight/salespro/aov-range')
        ]);

        if (!resDash.ok) throw new Error('Failed to fetch dashboard data');
        const jsonDash = await resDash.json();
        if (cancelled) return;
        setData(jsonDash);

        let jsonCity = [];
        if (resCity.ok) {
          jsonCity = await resCity.json();
          if (!cancelled) setRevenueByCity(Array.isArray(jsonCity) ? jsonCity : []);
        }
        let jsonAov = [];
        if (resAov.ok) {
          jsonAov = await resAov.json();
          if (!cancelled) setAovRange(Array.isArray(jsonAov) ? jsonAov : []);
        }
      } catch (err: any) {
        if (!cancelled) setError(err.message);
      } finally {
        if (!cancelled) setLoading(false);
      }
    };
    fetchData();
    return () => {
      cancelled = true;
    };
  }, [authFetch]);


  const [selectedRange, setSelectedRange] = useState<any>(null);
  const [showModal, setShowModal] = useState(false);
  const [hoveredCategory, setHoveredCategory] = useState<any>(null);
  const [modalPage, setModalPage] = useState(1);
  const modalItemsPerPage = 10;

  // Velocity Modal States
  const [selectedVelocityCat, setSelectedVelocityCat] = useState<any>(null);
  const [showVelocityModal, setShowVelocityModal] = useState(false);
  const [velocityModalPage, setVelocityModalPage] = useState(1);
  const [velocityTab, setVelocityTab] = useState('induk'); // 'induk' | 'variasi'

  if (loading) return (
    <div style={{ padding: '24px 28px', minHeight: '80vh', display: 'flex', flexDirection: 'column', fontFamily: 'Inter, system-ui, sans-serif', background: '#f8fafc' }}>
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
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '28px', background: 'white', padding: '16px 24px', borderRadius: '16px', border: '1px solid #e2e8f0' }}>
        <div>
          <div style={{ height: '24px', width: '280px', borderRadius: '6px', marginBottom: '8px' }} className="skeleton-shimmer" />
          <div style={{ height: '14px', width: '320px', borderRadius: '4px' }} className="skeleton-shimmer" />
        </div>
        <div style={{ height: '36px', width: '120px', borderRadius: '10px' }} className="skeleton-shimmer" />
      </div>

      <div style={{ display: 'flex', flexDirection: 'column', gap: '24px' }}>
        {/* Top 2 charts row */}
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(400px, 1fr))', gap: '24px' }}>
          {/* Chart 1: Revenue by Price Range Skeleton */}
          <div style={{ background: 'white', borderRadius: '16px', padding: '24px', border: '1px solid #e2e8f0' }}>
            <div style={{ height: '18px', width: '250px', borderRadius: '4px', marginBottom: '24px' }} className="skeleton-shimmer" />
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

          {/* Chart 2: Velocity Distribution Skeleton */}
          <div style={{ background: 'white', borderRadius: '16px', padding: '24px', border: '1px solid #e2e8f0' }}>
            <div style={{ height: '18px', width: '250px', borderRadius: '4px', marginBottom: '24px' }} className="skeleton-shimmer" />
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'center', gap: '32px' }}>
              <div style={{ width: '160px', height: '160px', borderRadius: '50%' }} className="skeleton-shimmer" />
              <div style={{ display: 'flex', flexDirection: 'column', gap: '12px', flex: 1 }}>
                {[1, 2, 3, 4].map((i) => (
                  <div key={i} style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                    <div style={{ width: '10px', height: '10px', borderRadius: '3px' }} className="skeleton-shimmer" />
                    <div style={{ height: '14px', width: '120px', borderRadius: '4px' }} className="skeleton-shimmer" />
                  </div>
                ))}
              </div>
            </div>
          </div>
        </div>

        {/* 6 Table Cards Skeletons */}
        {[1, 2, 3].map((rowIdx) => (
          <div key={rowIdx} style={{ display: 'grid', gridTemplateColumns: '1fr', gap: '24px' }}>
            <div style={{ background: 'white', borderRadius: '16px', padding: '24px', border: '1px solid #e2e8f0' }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: '20px', alignItems: 'center' }}>
                <div style={{ height: '18px', width: '220px', borderRadius: '4px' }} className="skeleton-shimmer" />
                <div style={{ height: '14px', width: '80px', borderRadius: '4px' }} className="skeleton-shimmer" />
              </div>
              <div style={{ display: 'flex', flexDirection: 'column', gap: '16px' }}>
                {[1, 2, 3].map((i) => (
                  <div key={i} style={{ display: 'flex', gap: '20px' }}>
                    <div style={{ height: '16px', flex: 3, borderRadius: '4px' }} className="skeleton-shimmer" />
                    <div style={{ height: '16px', flex: 1, borderRadius: '4px' }} className="skeleton-shimmer" />
                    <div style={{ height: '16px', flex: 1, borderRadius: '4px' }} className="skeleton-shimmer" />
                    <div style={{ height: '16px', flex: 1, borderRadius: '4px' }} className="skeleton-shimmer" />
                  </div>
                ))}
              </div>
            </div>
          </div>
        ))}
      </div>
    </div>
  );
  if (error) return <div className="db-content" style={{ padding: '24px', color: 'red' }}>Error: {error}</div>;
  if (!data) return <div className="db-content" style={{ padding: '24px' }}>Tidak ada data.</div>;

  const handleRangeClick = (range: any) => {
    setSelectedRange(range);
    setModalPage(1);
    setShowModal(true);
  };

  const handleVelocityClick = (cat: any) => {
    setSelectedVelocityCat(cat);
    setVelocityModalPage(1);
    setVelocityTab('induk');
    setShowVelocityModal(true);
  };

  const getProductsInRange = (rangeName: any) => {
    if (!rangeName) return [];

    let min = 0, max = Infinity;
    if (rangeName === '<20K') { min = 0; max = 19999; }
    else if (rangeName === '20K-50K') { min = 20000; max = 49999; }
    else if (rangeName === '50K-100K') { min = 50000; max = 99999; }
    else if (rangeName === '100K-150K') { min = 100000; max = 149999; }
    else if (rangeName === '150K-250K') { min = 150000; max = 249999; }
    else if (rangeName === '250K-500K') { min = 250000; max = 499999; }
    else if (rangeName === '500K-1JT') { min = 500000; max = 999999; }
    else if (rangeName === '1JT-2JT') { min = 1000000; max = 1999999; }
    else if (rangeName === '2JT-3JT') { min = 2000000; max = 2999999; }
    else if (rangeName === '3JT-4JT') { min = 3000000; max = 3999999; }
    else if (rangeName === '4JT-5JT') { min = 4000000; max = 4999999; }
    else if (rangeName === '5JT-6JT') { min = 5000000; max = 5999999; }
    else if (rangeName === '6JT-7JT') { min = 6000000; max = 6999999; }
    else if (rangeName === '7JT-8JT') { min = 7000000; max = 7999999; }
    else if (rangeName === '8JT-9JT') { min = 8000000; max = 8999999; }
    else if (rangeName === '9JT-10JT') { min = 9000000; max = 9999999; }
    else if (rangeName === '>10JT') { min = 10000000; max = Infinity; }

    return data.variasi_terlaris?.filter((item: any) => {
      const avgPrice = item.revenue / (item.total_terjual || 1);
      return avgPrice >= min && avgPrice <= max;
    }).sort((a: any, b: any) => b.revenue - a.revenue);
  };

  const getProductsInVelocityCat = (cat: any, tab: any) => {
    if (!cat) return [];
    const source = tab === 'induk' ? data.moving_sales_induk : data.moving_sales_variasi;
    return source?.filter((item: any) => item.kategori === cat).sort((a: any, b: any) => b.total_qty - a.total_qty) || [];
  };

  const velocityCounts: Record<string, number> = data.moving_sales_induk?.reduce((acc: Record<string, number>, curr: any) => {
    acc[curr.kategori] = (acc[curr.kategori] || 0) + 1;
    return acc;
  }, {});

  // Dynamic variables for Strategic Sales Insights
  const topPriceRange = data && data.range_harga?.length > 0 ? [...data.range_harga].sort((a, b) => b.revenue - a.revenue)[0] : null;
  const topQtyProduct = data && data.variasi_terlaris?.length > 0 ? data.variasi_terlaris[0] : null;
  const hotSellerCount = velocityCounts ? (velocityCounts['🔥 HOT SELLER'] || 0) : 0;
  const deadStockCount = velocityCounts ? (velocityCounts['❌ WARNING DEAD STOCK'] || 0) : 0;

  const velocityColors: Record<string, string> = {
    '🔥 HOT SELLER': '#10b981',
    '🚀 FAST MOVING': '#3b82f6',
    '👍 STABLE': '#6366f1',
    '⚠️ SLOW': '#f59e0b',
    '❌ WARNING DEAD STOCK': '#ef4444',
    'LOW DATA': '#94a3b8'
  };

  const handleSort = (tableKey: any, columnKey: any) => {
    let direction = 'asc';
    if (sortConfig[tableKey].key === columnKey && sortConfig[tableKey].direction === 'asc') {
      direction = 'desc';
    }
    setSortConfig({
      ...sortConfig,
      [tableKey]: { key: columnKey, direction }
    });
    if (pages[tableKey]) {
      setPages({ ...pages, [tableKey]: 1 });
    }
  };

  const getSortedData = (array: any, tableKey: any) => {
    if (!array) return [];
    const { key, direction } = sortConfig[tableKey];
    const sorted = [...array].sort((a, b) => {
      if (a[key] < b[key]) return direction === 'asc' ? -1 : 1;
      if (a[key] > b[key]) return direction === 'asc' ? 1 : -1;
      return 0;
    });
    return sorted;
  };

  const SortIcon = ({ tableKey, columnKey }: any) => {
    const active = sortConfig[tableKey].key === columnKey;
    const direction = sortConfig[tableKey].direction;
    return (
      <span style={{ marginLeft: '4px', opacity: active ? 1 : 0.2, fontSize: '10px' }}>
        {active ? (direction === 'asc' ? '▲' : '▼') : '↕'}
      </span>
    );
  };

  const Th = ({ label, tableKey, columnKey, align = 'left' }: any) => (
    <th
      onClick={() => handleSort(tableKey, columnKey)}
      style={{ cursor: 'pointer', textAlign: align, whiteSpace: 'nowrap' }}
    >
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: align === 'right' ? 'flex-end' : 'flex-start' }}>
        {label}
        <SortIcon tableKey={tableKey} columnKey={columnKey} />
      </div>
    </th>
  );

  const getStatusColor = (status: any) => {
    if (!status) return '#f1f5f9';
    if (status.includes('🔥') || status.includes('🚀')) return '#ecfdf5';
    if (status.includes('⭐') || status.includes('👍')) return '#eff6ff';
    if (status.includes('🐢') || status.includes('⚠️')) return '#fffbeb';
    if (status.includes('❌') || status.includes('🚨')) return '#fef2f2';
    return '#f1f5f9';
  };

  const getStatusTextColor = (status: any) => {
    if (!status) return '#475569';
    if (status.includes('🔥') || status.includes('🚀')) return '#059669';
    if (status.includes('⭐') || status.includes('👍')) return '#2563eb';
    if (status.includes('🐢') || status.includes('⚠️')) return '#d97706';
    if (status.includes('❌') || status.includes('🚨')) return '#dc2626';
    return '#475569';
  };

  const Badge = ({ text }: any) => (
    <span style={{
      background: getStatusColor(text),
      color: getStatusTextColor(text),
      padding: '4px 8px',
      borderRadius: '6px',
      fontSize: '11px',
      fontWeight: '600',
      display: 'inline-block'
    }}>
      {text}
    </span>
  );

  const paginate = (array: any, pageNumber: any) => {
    return array?.slice((pageNumber - 1) * itemsPerPage, pageNumber * itemsPerPage);
  };

  const downloadSalesReport = () => {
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
    doc.setFillColor(99, 102, 241); // Indigo-500
    doc.rect(0, 0, 210, 40, 'F');
    doc.setTextColor(255, 255, 255);
    doc.setFontSize(24);
    doc.setFont('helvetica', 'bold');
    doc.text('PROViO SalesPro', 14, 20);
    doc.setFontSize(11);
    doc.setFont('helvetica', 'normal');
    doc.text('Business Intelligence & Sales Velocity Analysis Report', 14, 28);
    doc.setFontSize(9);
    doc.text(`Generated: ${timestamp}`, 14, 34);

    // 1. Executive Summary
    let currentY = 55;
    currentY = addSectionTitle('1. Ringkasan Business Intelligence (Sales Summary)', currentY);
    const topPriceRange = data.range_harga?.sort((a: any, b: any) => b.revenue - a.revenue)[0];
    const summaryText = `Analisis SalesPro menunjukkan distribusi pendapatan terbesar berada pada rentang harga ${topPriceRange?.range_harga} dengan total kontribusi sebesar Rp ${topPriceRange?.revenue.toLocaleString()}. Secara keseluruhan, terdapat ${data.moving_sales_induk?.length} SKU Induk yang dianalisa dalam sistem Sales Velocity. Distribusi produk didominasi oleh kategori Hot Seller dan Fast Moving yang memberikan kontribusi perputaran stok paling aktif.`;
    const splitSummary = doc.splitTextToSize(summaryText, 180);
    doc.text(splitSummary, 14, currentY);
    currentY += (splitSummary.length * 5) + 10;

    // 2. Analisis Rentang Harga (Price Range Analysis)
    currentY = addSectionTitle('2. Distribusi Pendapatan per Rentang Harga', currentY);
    const priceRangeData = [
      ['Rentang Harga', 'Revenue (IDR)', 'Kontribusi (%)'],
      ...data.range_harga?.sort((a: any, b: any) => b.revenue - a.revenue).slice(0, 10).map((item: any) => [
        item.range_harga,
        `Rp ${item.revenue.toLocaleString()}`,
        `${item.kontribusi_revenue_pct}%`
      ])
    ];
    autoTable(doc, {
      startY: currentY,
      head: [priceRangeData[0]],
      body: priceRangeData.slice(1),
      theme: 'grid',
      headStyles: { fillColor: [99, 102, 241], textColor: 255 },
      styles: { fontSize: 9 },
      margin: { left: 14 }
    });
    currentY = ((doc as any).lastAutoTable?.finalY ?? 40) + 15;

    // 3. Top 5 Terlaris (Variasi)
    if (currentY > 240) { doc.addPage(); currentY = 20; }
    currentY = addSectionTitle('3. Top 5 Produk Terlaris (SKU Variasi)', currentY);
    const topSalesData = [
      ['Rank', 'Nama Produk', 'Terjual', 'Revenue (IDR)'],
      ...data.variasi_terlaris?.slice(0, 5).map((item: any) => [
        `#${item.rank_variasi}`,
        item.nama_produk.length > 50 ? item.nama_produk.substring(0, 50) + '...' : item.nama_produk,
        item.total_terjual.toLocaleString(),
        `Rp ${item.revenue.toLocaleString()}`
      ])
    ];
    autoTable(doc, {
      startY: currentY,
      head: [topSalesData[0]],
      body: topSalesData.slice(1),
      theme: 'striped',
      headStyles: { fillColor: [16, 185, 129], textColor: 255 },
      styles: { fontSize: 8 },
      margin: { left: 14 }
    });
    currentY = ((doc as any).lastAutoTable?.finalY ?? 40) + 15;

    // 4. Sales Velocity Analysis
    if (currentY > 240) { doc.addPage(); currentY = 20; }
    currentY = addSectionTitle('4. Analisis Kecepatan Penjualan (Sales Velocity)', currentY);
    const velocityData = [
      ['Kategori Velocity', 'Jumlah SKU', 'Rekomendasi'],
      ['HOT SELLER', velocityCounts['🔥 HOT SELLER'] || 0, 'Prioritas Stok / Scaling'],
      ['FAST MOVING', velocityCounts['🚀 FAST MOVING'] || 0, 'Monitoring Rutin'],
      ['STABLE', velocityCounts['👍 STABLE'] || 0, 'Maintenance Harga'],
      ['SLOW', velocityCounts['⚠️ SLOW'] || 0, 'Promosi Aktif'],
      ['WARNING DEAD STOCK', velocityCounts['❌ WARNING DEAD STOCK'] || 0, 'Cuci Gudang / Evaluasi']
    ];
    autoTable(doc, {
      startY: currentY,
      head: [velocityData[0]],
      body: velocityData.slice(1),
      theme: 'grid',
      headStyles: { fillColor: [31, 41, 55], textColor: 255 },
      styles: { fontSize: 9 },
      margin: { left: 14 }
    });
    currentY = ((doc as any).lastAutoTable?.finalY ?? 40) + 15;

    // 5. Analisis Geografis (Geographical Revenue Analysis)
    if (revenueByCity && revenueByCity.length > 0) {
      if (currentY > 240) { doc.addPage(); currentY = 20; }
      currentY = addSectionTitle('5. Kontribusi Pendapatan Geografis (Top 5 Kota)', currentY);
      const cityTableData = [
        ['Peringkat', 'Kota / Kabupaten', 'Total Revenue (IDR)'],
        ...revenueByCity.slice(0, 5).map((c, i) => [
          `#${i + 1}`,
          c.City || c.city,
          `Rp ${(c.Revenue || c.revenue || 0).toLocaleString('id-ID')}`
        ])
      ];
      autoTable(doc, {
        startY: currentY,
        head: [cityTableData[0]],
        body: cityTableData.slice(1),
        theme: 'striped',
        headStyles: { fillColor: [99, 102, 241], textColor: 255 },
        styles: { fontSize: 9 },
        margin: { left: 14 }
      });
      currentY = ((doc as any).lastAutoTable?.finalY ?? 40) + 15;
    }

    // 6. Distribusi Daya Beli Pembeli (AOV Range Distribution)
    if (aovRange && aovRange.length > 0) {
      if (currentY > 240) { doc.addPage(); currentY = 20; }
      currentY = addSectionTitle('6. Analisis Segmentasi Keranjang Belanja Pembeli (AOV Range)', currentY);
      const aovTableData = [
        ['Rentang Belanja', 'Jumlah Pembeli Unik', 'Total Pendapatan (IDR)'],
        ...aovRange.map(item => [
          item.Range || item.range,
          `${(item.UserCount || item.user_count || 0).toLocaleString()} Pembeli`,
          `Rp ${(item.TotalRevenue || item.total_revenue || 0).toLocaleString('id-ID')}`
        ])
      ];
      autoTable(doc, {
        startY: currentY,
        head: [aovTableData[0]],
        body: aovTableData.slice(1),
        theme: 'grid',
        headStyles: { fillColor: [31, 41, 55], textColor: 255 },
        styles: { fontSize: 9 },
        margin: { left: 14 }
      });
      currentY = ((doc as any).lastAutoTable?.finalY ?? 40) + 15;
    }

    // 7. Decision Engine Recommendation
    if (currentY > 230) { doc.addPage(); currentY = 20; }
    currentY = addSectionTitle('7. Decision Engine Recommendation (Rekomendasi Strategis Penjualan)', currentY);
    doc.setFont('helvetica', 'bold'); doc.text('Tindakan Prioritas:', 14, currentY); doc.setFont('helvetica', 'normal');
    currentY += 6;
    doc.text([
      `- Fokus Stok & Scaling: Amankan inventaris untuk produk berstatus HOT SELLER (${velocityCounts['🔥 HOT SELLER'] || 0} SKU) guna mengantisipasi stock-out.`,
      `- Promosi Agresif: Luncurkan program bundling/diskon untuk SKU yang masuk kategori SLOW (${velocityCounts['⚠️ SLOW'] || 0} SKU) dan WARNING DEAD STOCK (${velocityCounts['❌ WARNING DEAD STOCK'] || 0} SKU) guna likuidasi modal.`,
      `- Ekspansi Wilayah: Tingkatkan penetrasi pemasaran terarah pada kota dengan kontribusi pendapatan tertinggi (${revenueByCity[0]?.City || revenueByCity[0]?.city || 'N/A'}).`
    ], 18, currentY);
    currentY += 20;

    // 8. Kesimpulan (Conclusion)
    if (currentY > 240) { doc.addPage(); currentY = 20; }
    currentY = addSectionTitle('8. Kesimpulan (Conclusion)', currentY);
    const topAov = aovRange && aovRange.length > 0 ? (aovRange[0]?.Range || aovRange[0]?.range) : 'N/A';
    const conclusionText = `Analisis keseluruhan menunjukkan bahwa performa penjualan didukung oleh perputaran produk pada kategori Fast Moving. Dengan mayoritas transaksi terkonsentrasi pada AOV ${topAov}, strategi penetapan harga ke depan harus difokuskan pada optimalisasi rata-rata nilai transaksi (AOV) melalui upsell/cross-sell.`;
    const splitConclusion = doc.splitTextToSize(conclusionText, 180);
    doc.text(splitConclusion, 14, currentY);

    // Footer
    const pageCount = ((doc as any).internal.getNumberOfPages());
    for (let i = 1; i <= pageCount; i++) {
      doc.setPage(i);
      doc.setFontSize(8);
      doc.setTextColor(150);
      doc.text(`PROViO SalesPro - Sales Intelligence Report | Page ${i} of ${pageCount}`, 105, 285, { align: 'center' });
    }

    doc.save(`PROViO_SalesPro_Executive_Report_${new Date().toISOString().split('T')[0]}.pdf`);
  };


  return (
    <>
      <Topbar title="PROViO SalesPro" subtitle="Visualisasi Kinerja & Insight Penjualan" />

      <div className="db-content" style={{ display: 'flex', flexDirection: 'column', gap: '20px' }}>

        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 380px), 1fr))', gap: '20px' }}>

          {/* Chart 1: Revenue by Price Range */}
          <div className="chart-card">
            <div className="chart-card-header">
              <div className="chart-card-title">Revenue berdasarkan Rentang Harga (Rp)</div>
            </div>
            <div style={{ padding: '20px' }}>
              <div style={{ display: 'flex', flexDirection: 'column', gap: '16px' }}>
                {data.range_harga?.sort((a: any, b: any) => b.revenue - a.revenue).slice(0, 5).map((item: any, i: any) => {
                  const maxRev = Math.max(...data.range_harga.map((h: any) => h.revenue));
                  const width = (item.revenue / maxRev) * 100;
                  return (
                    <div
                      key={i}
                      onClick={() => handleRangeClick(item.range_harga)}
                      style={{ display: 'flex', flexDirection: 'column', gap: '4px', cursor: 'pointer' }}
                      className="range-bar-row"
                    >
                      <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: '12px', fontWeight: '600', color: '#475569' }}>
                        <span>{item.range_harga}</span>
                        <span>Rp {item.revenue.toLocaleString('id-ID')}</span>
                      </div>
                      <div style={{ width: '100%', height: '10px', background: '#f1f5f9', borderRadius: '5px', overflow: 'hidden' }}>
                        <div style={{
                          width: `${width}%`,
                          height: '100%',
                          background: 'linear-gradient(90deg, #3b82f6, #2563eb)',
                          borderRadius: '5px',
                          transition: 'width 1s ease-in-out'
                        }}></div>
                      </div>
                    </div>
                  )
                })}
              </div>
            </div>
          </div>

          {/* Chart 2: Velocity Distribution */}
          <div className="chart-card">
            <div className="chart-card-header">
              <div className="chart-card-title">Distribusi Kecepatan Penjualan Produk</div>
            </div>
            <div style={{ padding: '20px', display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'center', gap: '24px 32px' }}>
              <div style={{ position: 'relative', width: '160px', height: '160px' }}>
                <svg width="160" height="160" viewBox="0 0 36 36" style={{ transform: 'rotate(-90deg)', transition: 'all 0.3s ease' }}>
                  {(() => {
                    const total = data.moving_sales_induk?.length || 1;
                    let offset = 0;
                    return Object.entries(velocityCounts || {}).map(([cat, count], i) => {
                      const percent = (count / total) * 100;
                      const stroke = (percent * 100) / 100;
                      const dashArray = `${stroke} ${100 - stroke}`;
                      const dashOffset = 100 - offset;
                      offset += percent;
                      const isActive = hoveredCategory === cat;
                      return (
                        <circle
                          key={i}
                          cx="18" cy="18" r="15.915"
                          fill="transparent"
                          stroke={velocityColors[cat] || '#cbd5e1'}
                          strokeWidth={isActive ? "4.5" : "3.5"}
                          strokeDasharray={dashArray}
                          strokeDashoffset={dashOffset}
                          onMouseEnter={() => setHoveredCategory(cat)}
                          onMouseLeave={() => setHoveredCategory(null)}
                          onClick={() => handleVelocityClick(cat)}
                          style={{
                            cursor: 'pointer',
                            transition: 'stroke-width 0.3s ease, opacity 0.3s ease',
                            opacity: hoveredCategory && !isActive ? 0.3 : 1
                          }}
                        />
                      );
                    });
                  })()}
                </svg>
                <div style={{
                  position: 'absolute',
                  top: '50%',
                  left: '50%',
                  transform: 'translate(-50%, -50%)',
                  textAlign: 'center',
                  width: '100%',
                  pointerEvents: 'none'
                }}>
                  <div style={{ fontSize: hoveredCategory ? '10px' : '14px', fontWeight: 'bold', color: '#1e293b' }}>
                    {hoveredCategory ? hoveredCategory.replace(/[^\w\s]/gi, '').trim() : `${data.moving_sales_induk?.length}`}
                  </div>
                  <div style={{ fontSize: '9px', color: '#64748b', textTransform: 'uppercase', letterSpacing: '0.5px' }}>
                    {hoveredCategory ? `${velocityCounts[hoveredCategory]} Produk` : 'Total SKU'}
                  </div>
                </div>
              </div>
              <div style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
                {Object.entries(velocityCounts || {}).sort((a, b) => b[1] - a[1]).map(([cat, count], i) => (
                  <div
                    key={i}
                    onMouseEnter={() => setHoveredCategory(cat)}
                    onMouseLeave={() => setHoveredCategory(null)}
                    onClick={() => handleVelocityClick(cat)}
                    style={{
                      display: 'flex',
                      alignItems: 'center',
                      gap: '8px',
                      cursor: 'pointer',
                      opacity: hoveredCategory && hoveredCategory !== cat ? 0.4 : 1,
                      transition: 'opacity 0.2s ease',
                      padding: '2px 8px',
                      borderRadius: '4px',
                      background: hoveredCategory === cat ? '#f1f5f9' : 'transparent'
                    }}
                  >
                    <div style={{ width: '10px', height: '10px', borderRadius: '3px', background: velocityColors[cat] || '#cbd5e1' }}></div>
                    <span style={{ fontSize: '11px', fontWeight: '600', color: hoveredCategory === cat ? '#1e293b' : '#475569' }}>
                      {cat.split(' ').slice(1).join(' ')}: {count}
                    </span>
                  </div>
                ))}
              </div>
            </div>
          </div>

        </div>

        {/* Row 1: Velocity SKU Induk & Variasi */}
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 460px), 1fr))', gap: '20px' }}>
          {/* 1. Moving Sales SKU Induk */}
          <div className="chart-card" style={{ display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
            <div className="chart-card-header" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '12px' }}>
              <div className="chart-card-title">Velocity SKU Induk ({data.moving_sales_induk?.length || 0})</div>
              <Link href="/insight/salespro/sku-velocity?tab=induk" style={{ fontSize: '12px', color: '#2563eb', fontWeight: '600', whiteSpace: 'nowrap' }}>Lihat Detail →</Link>
            </div>
            <div>
              <table className="stack-table sku-table" style={{ width: '100%', tableLayout: 'fixed', fontSize: '12px' }}>
                <colgroup>
                  <col style={{ width: '44%' }} />
                  <col style={{ width: '16%' }} />
                  <col style={{ width: '14%' }} />
                  <col style={{ width: '26%' }} />
                </colgroup>
                <thead>
                  <tr>
                    <Th label="Nama Produk" tableKey="movingInduk" columnKey="nama_produk" />
                    <Th label="Qty" tableKey="movingInduk" columnKey="total_qty" align="right" />
                    <Th label="Score" tableKey="movingInduk" columnKey="velocity_score" align="right" />
                    <Th label="Kategori" tableKey="movingInduk" columnKey="kategori" />
                  </tr>
                </thead>
                <tbody>
                  {paginate(getSortedData(data.moving_sales_induk, 'movingInduk'), 1)?.slice(0, 5).map((item: any, i: any) => (
                    <tr key={i}>
                      <td className="sku-name" style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }} title={item.nama_produk}>{item.nama_produk}</td>
                      <td style={{ textAlign: 'right', whiteSpace: 'nowrap', fontVariantNumeric: 'tabular-nums' }}>{item.total_qty}</td>
                      <td style={{ textAlign: 'right', whiteSpace: 'nowrap', fontVariantNumeric: 'tabular-nums' }}>{item.velocity_score}</td>
                      <td style={{ overflow: 'hidden' }}><Badge text={item.kategori} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>

          {/* 2. Moving Sales SKU Variasi */}
          <div className="chart-card" style={{ display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
            <div className="chart-card-header" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '12px' }}>
              <div className="chart-card-title">Velocity SKU Variasi ({data.moving_sales_variasi?.length || 0})</div>
              <Link href="/insight/salespro/sku-velocity?tab=variasi" style={{ fontSize: '12px', color: '#2563eb', fontWeight: '600', whiteSpace: 'nowrap' }}>Lihat Detail →</Link>
            </div>
            <div>
              <table className="stack-table sku-table" style={{ width: '100%', tableLayout: 'fixed', fontSize: '12px' }}>
                <colgroup>
                  <col style={{ width: '36%' }} />
                  <col style={{ width: '24%' }} />
                  <col style={{ width: '14%' }} />
                  <col style={{ width: '26%' }} />
                </colgroup>
                <thead>
                  <tr>
                    <Th label="Produk" tableKey="movingVariasi" columnKey="nama_produk" />
                    <Th label="Variasi" tableKey="movingVariasi" columnKey="nama_variasi" />
                    <Th label="Qty" tableKey="movingVariasi" columnKey="total_qty" align="right" />
                    <Th label="Kategori" tableKey="movingVariasi" columnKey="kategori" />
                  </tr>
                </thead>
                <tbody>
                  {paginate(getSortedData(data.moving_sales_variasi, 'movingVariasi'), 1)?.slice(0, 5).map((item: any, i: any) => (
                    <tr key={i}>
                      <td className="sku-name" style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }} title={item.nama_produk}>{item.nama_produk}</td>
                      <td style={{ color: '#64748b', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }} title={item.nama_variasi}>{item.nama_variasi}</td>
                      <td style={{ textAlign: 'right', whiteSpace: 'nowrap', fontVariantNumeric: 'tabular-nums' }}>{item.total_qty}</td>
                      <td style={{ overflow: 'hidden' }}><Badge text={item.kategori} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        </div>

        {/* Row 2: Terlaris Variasi & Distribusi Harga */}
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 460px), 1fr))', gap: '20px' }}>
          {/* 3. Terlaris Variasi */}
          <div className="chart-card" style={{ display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
            <div className="chart-card-header" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '12px' }}>
              <div className="chart-card-title">Terlaris berdasarkan SKU Variasi ({data.variasi_terlaris?.length || 0})</div>
              <Link href="/insight/salespro/terlaris-variasi" style={{ fontSize: '12px', color: '#2563eb', fontWeight: '600', whiteSpace: 'nowrap' }}>Lihat Detail →</Link>
            </div>
            <div>
              <table className="stack-table sku-table" style={{ width: '100%', tableLayout: 'fixed', fontSize: '12px' }}>
                <colgroup>
                  <col style={{ width: '12%' }} />
                  <col style={{ width: '44%' }} />
                  <col style={{ width: '16%' }} />
                  <col style={{ width: '28%' }} />
                </colgroup>
                <thead>
                  <tr>
                    <Th label="Rank" tableKey="terlaris" columnKey="rank_variasi" />
                    <Th label="Produk" tableKey="terlaris" columnKey="nama_produk" />
                    <Th label="Terjual" tableKey="terlaris" columnKey="total_terjual" align="right" />
                    <Th label="Revenue" tableKey="terlaris" columnKey="revenue" align="right" />
                  </tr>
                </thead>
                <tbody>
                  {paginate(getSortedData(data.variasi_terlaris, 'terlaris'), 1)?.slice(0, 5).map((item: any, i: any) => (
                    <tr key={i}>
                      <td style={{ whiteSpace: 'nowrap', fontWeight: 600, color: '#64748b' }}>#{item.rank_variasi}</td>
                      <td className="sku-name" style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }} title={item.nama_produk}>{item.nama_produk}</td>
                      <td style={{ textAlign: 'right', whiteSpace: 'nowrap', fontVariantNumeric: 'tabular-nums' }}>{item.total_terjual}</td>
                      <td style={{ textAlign: 'right', fontWeight: '600', whiteSpace: 'nowrap', fontVariantNumeric: 'tabular-nums' }}>Rp {item.revenue.toLocaleString('id-ID')}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>

          {/* 4. Range Harga */}
          <div className="chart-card" style={{ display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
            <div className="chart-card-header" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '12px' }}>
              <div className="chart-card-title">Distribusi Harga</div>
              <Link href="/insight/salespro/range-harga" style={{ fontSize: '12px', color: '#2563eb', fontWeight: '600', whiteSpace: 'nowrap' }}>Lihat Detail →</Link>
            </div>
            <div>
              <table className="stack-table sku-table" style={{ width: '100%', tableLayout: 'fixed', fontSize: '12px' }}>
                <colgroup>
                  <col style={{ width: '38%' }} />
                  <col style={{ width: '38%' }} />
                  <col style={{ width: '24%' }} />
                </colgroup>
                <thead>
                  <tr>
                    <Th label="Range Harga" tableKey="rangeHarga" columnKey="range_harga" />
                    <Th label="Revenue" tableKey="rangeHarga" columnKey="revenue" align="right" />
                    <Th label="Kontribusi" tableKey="rangeHarga" columnKey="kontribusi_revenue_pct" align="right" />
                  </tr>
                </thead>
                <tbody>
                  {getSortedData(data.range_harga, 'rangeHarga')?.slice(0, 5).map((item, i) => (
                    <tr key={i}>
                      <td className="sku-name" style={{ whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>{item.range_harga}</td>
                      <td style={{ textAlign: 'right', fontWeight: '600', whiteSpace: 'nowrap', fontVariantNumeric: 'tabular-nums' }}>Rp {item.revenue.toLocaleString('id-ID')}</td>
                      <td style={{ textAlign: 'right', whiteSpace: 'nowrap', fontVariantNumeric: 'tabular-nums' }}>{item.kontribusi_revenue_pct}%</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        </div>

        {/* Row 3: Performa Produk SKU Induk & Variasi */}
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 460px), 1fr))', gap: '20px' }}>
          {/* 5. Performa Induk */}
          <div className="chart-card" style={{ display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
            <div className="chart-card-header" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '12px' }}>
              <div className="chart-card-title">Performa Produk SKU Induk ({data.performa_induk?.length || 0})</div>
              <Link href="/insight/salespro/sku-performance?tab=induk" style={{ fontSize: '12px', color: '#2563eb', fontWeight: '600', whiteSpace: 'nowrap' }}>Lihat Detail →</Link>
            </div>
            <div>
              <table className="stack-table sku-table" style={{ width: '100%', tableLayout: 'fixed', fontSize: '12px' }}>
                <colgroup>
                  <col style={{ width: '48%' }} />
                  <col style={{ width: '26%' }} />
                  <col style={{ width: '26%' }} />
                </colgroup>
                <thead>
                  <tr>
                    <Th label="Produk" tableKey="performaInduk" columnKey="nama_produk" />
                    <Th label="Revenue" tableKey="performaInduk" columnKey="revenue" align="right" />
                    <Th label="Demand" tableKey="performaInduk" columnKey="demand_status" />
                  </tr>
                </thead>
                <tbody>
                  {paginate(getSortedData(data.performa_induk, 'performaInduk'), 1)?.slice(0, 5).map((item: any, i: any) => (
                    <tr key={i}>
                      <td className="sku-name" style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }} title={item.nama_produk}>{item.nama_produk}</td>
                      <td style={{ textAlign: 'right', fontWeight: '600', whiteSpace: 'nowrap', fontVariantNumeric: 'tabular-nums' }}>Rp {item.revenue.toLocaleString('id-ID')}</td>
                      <td style={{ overflow: 'hidden' }}><Badge text={item.demand_status} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>

          {/* 6. Performa Variasi */}
          <div className="chart-card" style={{ display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
            <div className="chart-card-header" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '12px' }}>
              <div className="chart-card-title">Performa SKU Variasi ({data.performa_variasi?.length || 0})</div>
              <Link href="/insight/salespro/sku-performance?tab=variasi" style={{ fontSize: '12px', color: '#2563eb', fontWeight: '600', whiteSpace: 'nowrap' }}>Lihat Detail →</Link>
            </div>
            <div>
              <table className="stack-table sku-table" style={{ width: '100%', tableLayout: 'fixed', fontSize: '12px' }}>
                <colgroup>
                  <col style={{ width: '32%' }} />
                  <col style={{ width: '20%' }} />
                  <col style={{ width: '24%' }} />
                  <col style={{ width: '24%' }} />
                </colgroup>
                <thead>
                  <tr>
                    <Th label="Produk" tableKey="performaVariasi" columnKey="nama_produk" />
                    <Th label="Variasi" tableKey="performaVariasi" columnKey="nama_variasi" />
                    <Th label="Revenue" tableKey="performaVariasi" columnKey="revenue" align="right" />
                    <Th label="Demand" tableKey="performaVariasi" columnKey="demand_status" />
                  </tr>
                </thead>
                <tbody>
                  {paginate(getSortedData(data.performa_variasi, 'performaVariasi'), 1)?.slice(0, 5).map((item: any, i: any) => (
                    <tr key={i}>
                      <td className="sku-name" style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }} title={item.nama_produk}>{item.nama_produk}</td>
                      <td style={{ color: '#64748b', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }} title={item.nama_variasi}>{item.nama_variasi}</td>
                      <td style={{ textAlign: 'right', fontWeight: '600', whiteSpace: 'nowrap', fontVariantNumeric: 'tabular-nums' }}>Rp {item.revenue.toLocaleString('id-ID')}</td>
                      <td style={{ overflow: 'hidden' }}><Badge text={item.demand_status} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        </div>

        <div className="premium-card" style={{ padding: '24px' }}>
          <div style={{ marginBottom: '20px' }}>
            <h3 className="section-title">SalesPro™ Strategic Sales Insights</h3>
            <p className="section-desc">Rekomendasi optimasi strategi penetapan harga, manajemen persediaan stok, dan akselerasi volume penjualan berbasis data.</p>
          </div>
          <div style={{ display: 'flex', flexDirection: 'column', gap: '24px' }}>
            {/* Insight 1: Price Point */}
            <div className="insight-item-min">
              <span style={{ color: '#3b82f6', fontWeight: '800', fontSize: '12px' }}>01</span>
              <p style={{ fontSize: '14px', color: '#475569', lineHeight: '1.6' }}>
                <strong>Fokus Rentang Harga:</strong> {topPriceRange ? (
                  <>Rentang harga <strong style={{ color: '#0f172a' }}>{topPriceRange.range_harga}</strong> menyumbangkan kontribusi pendapatan terbesar senilai <strong style={{ color: '#10b981' }}>Rp {topPriceRange.revenue.toLocaleString('id-ID')}</strong> ({topPriceRange.kontribusi_revenue_pct}% dari total). Fokuskan kampanye pemasaran dan bundle pack pada rentang harga manis ini.</>
                ) : (
                  <>Analisis kontribusi harga berjalan stabil. Terus pantau margin produk terlaris Anda.</>
                )}
              </p>
            </div>

            {/* Insight 2: Sales Velocity Allocation */}
            <div className="insight-item-min">
              <span style={{ color: '#10b981', fontWeight: '800', fontSize: '12px' }}>02</span>
              <p style={{ fontSize: '14px', color: '#475569', lineHeight: '1.6' }}>
                <strong>Manajemen Kecepatan Stok:</strong> Terdeteksi <strong style={{ color: '#10b981' }}>{hotSellerCount} SKU</strong> masuk kategori Hot Seller yang memerlukan restock cepat. Sementara itu, terdapat <strong style={{ color: '#ef4444' }}>{deadStockCount} SKU</strong> dalam kategori Dead Stock yang memerlukan promo cuci gudang segera guna melikuidasi modal.
              </p>
            </div>

            {/* Insight 3: Highest Volume Performer */}
            <div className="insight-item-min">
              <span style={{ color: '#6366f1', fontWeight: '800', fontSize: '12px' }}>03</span>
              <p style={{ fontSize: '14px', color: '#475569', lineHeight: '1.6' }}>
                <strong>Rencana Tindakan Penjualan:</strong> {topQtyProduct ? (
                  <>Produk <strong style={{ color: '#0f172a' }}>{topQtyProduct.nama_produk}</strong> memimpin volume penjualan dengan total <strong style={{ color: '#6366f1' }}>{topQtyProduct.total_terjual.toLocaleString()} unit</strong> terjual (Revenue: <strong style={{ color: '#10b981' }}>Rp {topQtyProduct.revenue.toLocaleString('id-ID')}</strong>). Pertimbangkan program cross-sell dengan SKU komplementer untuk menaikkan Average Order Value (AOV).</>
                ) : (
                  <>Alokasikan sumber daya logistik dan support promo ke produk unggulan dengan margin terbaik.</>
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

      {/* Range Detail Modal */}
      {showModal && (
        <div style={{
          position: 'fixed',
          top: 0, left: 0, right: 0, bottom: 0,
          background: 'rgba(15,23,42,0.6)',
          backdropFilter: 'blur(4px)',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          zIndex: 1000,
          padding: '20px'
        }} onClick={() => setShowModal(false)}>
          <div style={{
            background: 'white',
            width: '100%',
            maxHeight: '85vh',
            maxWidth: '900px',
            borderRadius: '24px',
            boxShadow: '0 25px 50px -12px rgba(0,0,0,0.25)',
            display: 'flex',
            flexDirection: 'column',
            overflow: 'hidden'
          }} onClick={(e) => e.stopPropagation()}>
            <div style={{ padding: '24px', borderBottom: '1px solid #f1f5f9', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <div>
                <h2 style={{ fontSize: '18px', fontWeight: '800', color: '#0f172a' }}>Daftar Produk Range {selectedRange}</h2>
                <p style={{ fontSize: '13px', color: '#64748b', marginTop: '2px' }}>Menampilkan variasi produk dengan harga rata-rata dalam rentang ini.</p>
              </div>
              <button
                onClick={() => setShowModal(false)}
                style={{ padding: '8px', borderRadius: '8px', border: 'none', background: '#f1f5f9', cursor: 'pointer' }}
              >
                ✕
              </button>
            </div>
            <div style={{ flex: 1, overflowY: 'auto', padding: '0 24px' }}>
              <table className="stack-table sku-table">
                <thead style={{ position: 'sticky', top: 0, background: 'white', zIndex: 10 }}>
                  <tr>
                    <th>Produk</th>
                    <th>Variasi</th>
                    <th style={{ textAlign: 'right' }}>Terjual</th>
                    <th style={{ textAlign: 'right' }}>Harga Jual</th>
                    <th style={{ textAlign: 'right' }}>Revenue</th>
                  </tr>
                </thead>
                <tbody>
                  {(() => {
                    const allInRange = getProductsInRange(selectedRange);
                    const paginated = allInRange.slice((modalPage - 1) * modalItemsPerPage, modalPage * modalItemsPerPage);
                    return paginated.map((prod: any, idx: any) => (
                      <tr key={idx}>
                        <td className="sku-name">{prod.nama_produk}</td>
                        <td style={{ color: '#64748b' }}>{prod.nama_variasi}</td>
                        <td style={{ textAlign: 'right' }}>{prod.total_terjual}</td>
                        <td style={{ textAlign: 'right', fontWeight: '600', color: '#2563eb' }}>
                          Rp {Math.round(prod.revenue / (prod.total_terjual || 1)).toLocaleString('id-ID')}
                        </td>
                        <td style={{ textAlign: 'right', fontWeight: '700' }}>{prod.revenue.toLocaleString('id-ID')}</td>
                      </tr>
                    ));
                  })()}
                  {getProductsInRange(selectedRange).length === 0 && (
                    <tr>
                      <td colSpan={5} style={{ textAlign: 'center', padding: '40px', color: '#94a3b8' }}>Tidak ada data detail untuk rentang harga ini.</td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
            <div style={{ padding: '16px 24px', borderTop: '1px solid #f1f5f9', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: '12px' }}>
                <button
                  onClick={() => setModalPage(p => Math.max(1, p - 1))}
                  disabled={modalPage === 1}
                  className="db-filter-btn"
                  style={{ padding: '6px 12px', fontSize: '12px', opacity: modalPage === 1 ? 0.5 : 1 }}
                >
                  Prev
                </button>
                <span style={{ fontSize: '13px', fontWeight: '600', color: '#475569' }}>
                  Halaman {modalPage} dari {Math.ceil(getProductsInRange(selectedRange).length / modalItemsPerPage)}
                </span>
                <button
                  onClick={() => setModalPage(p => Math.min(Math.ceil(getProductsInRange(selectedRange).length / modalItemsPerPage), p + 1))}
                  disabled={modalPage >= Math.ceil(getProductsInRange(selectedRange).length / modalItemsPerPage)}
                  className="db-filter-btn"
                  style={{ padding: '6px 12px', fontSize: '12px', opacity: modalPage >= Math.ceil(getProductsInRange(selectedRange).length / modalItemsPerPage) ? 0.5 : 1 }}
                >
                  Next
                </button>
              </div>
              <button
                onClick={() => setShowModal(false)}
                className="login-btn"
                style={{ padding: '8px 24px' }}
              >
                Tutup
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Velocity Category Detail Modal */}
      {showVelocityModal && (
        <div style={{
          position: 'fixed',
          top: 0, left: 0, right: 0, bottom: 0,
          background: 'rgba(15,23,42,0.6)',
          backdropFilter: 'blur(4px)',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          zIndex: 1000,
          padding: '20px'
        }} onClick={() => setShowVelocityModal(false)}>
          <div style={{
            background: 'white',
            width: '100%',
            maxHeight: '85vh',
            maxWidth: '900px',
            borderRadius: '24px',
            boxShadow: '0 25px 50px -12px rgba(0,0,0,0.25)',
            display: 'flex',
            flexDirection: 'column',
            overflow: 'hidden'
          }} onClick={(e) => e.stopPropagation()}>
            <div style={{ padding: '24px', borderBottom: '1px solid #f1f5f9', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <div>
                <h2 style={{ fontSize: '18px', fontWeight: '800', color: '#0f172a', display: 'flex', alignItems: 'center', gap: '8px' }}>
                  <span>Kategori Kecepatan:</span> <Badge text={selectedVelocityCat} />
                </h2>
                <p style={{ fontSize: '13px', color: '#64748b', marginTop: '4px' }}>Daftar produk dan variasi yang termasuk dalam klasifikasi kecepatan penjualan ini.</p>
              </div>
              <button
                onClick={() => setShowVelocityModal(false)}
                style={{ padding: '8px', borderRadius: '8px', border: 'none', background: '#f1f5f9', cursor: 'pointer' }}
              >
                ✕
              </button>
            </div>

            {/* Tab Switcher */}
            <div style={{ padding: '0 24px', borderBottom: '1px solid #e2e8f0', display: 'flex', gap: '16px' }}>
              <button
                onClick={() => { setVelocityTab('induk'); setVelocityModalPage(1); }}
                style={{
                  padding: '12px 16px',
                  background: 'none',
                  border: 'none',
                  borderBottom: velocityTab === 'induk' ? '3px solid #6366f1' : '3px solid transparent',
                  color: velocityTab === 'induk' ? '#6366f1' : '#64748b',
                  fontWeight: velocityTab === 'induk' ? '800' : '600',
                  fontSize: '14px',
                  cursor: 'pointer',
                  transition: 'all 0.2s'
                }}
              >
                SKU Induk ({data.moving_sales_induk?.filter((item: any) => item.kategori === selectedVelocityCat).length || 0})
              </button>
              <button
                onClick={() => { setVelocityTab('variasi'); setVelocityModalPage(1); }}
                style={{
                  padding: '12px 16px',
                  background: 'none',
                  border: 'none',
                  borderBottom: velocityTab === 'variasi' ? '3px solid #6366f1' : '3px solid transparent',
                  color: velocityTab === 'variasi' ? '#6366f1' : '#64748b',
                  fontWeight: velocityTab === 'variasi' ? '800' : '600',
                  fontSize: '14px',
                  cursor: 'pointer',
                  transition: 'all 0.2s'
                }}
              >
                SKU Variasi ({data.moving_sales_variasi?.filter((item: any) => item.kategori === selectedVelocityCat).length || 0})
              </button>
            </div>

            <div style={{ flex: 1, overflowY: 'auto', padding: '16px 24px' }}>
              <table className="stack-table sku-table">
                <thead style={{ position: 'sticky', top: 0, background: 'white', zIndex: 10 }}>
                  <tr>
                    <th>Nama Produk</th>
                    {velocityTab === 'variasi' && <th>Variasi</th>}
                    <th style={{ textAlign: 'center' }}>Total Qty</th>
                    {velocityTab === 'induk' && <th style={{ textAlign: 'center' }}>Velocity Score</th>}
                  </tr>
                </thead>
                <tbody>
                  {(() => {
                    const allInCat = getProductsInVelocityCat(selectedVelocityCat, velocityTab);
                    const paginated = allInCat.slice((velocityModalPage - 1) * modalItemsPerPage, velocityModalPage * modalItemsPerPage);
                    return paginated.map((prod: any, idx: any) => (
                      <tr key={idx}>
                        <td className="sku-name">{prod.nama_produk}</td>
                        {velocityTab === 'variasi' && <td style={{ color: '#64748b', fontWeight: '600' }}>{prod.nama_variasi}</td>}
                        <td style={{ textAlign: 'center', fontWeight: '700' }}>{prod.total_qty}</td>
                        {velocityTab === 'induk' && <td style={{ textAlign: 'center', fontWeight: '800', color: '#3b82f6' }}>{prod.velocity_score}</td>}
                      </tr>
                    ));
                  })()}
                  {getProductsInVelocityCat(selectedVelocityCat, velocityTab).length === 0 && (
                    <tr>
                      <td colSpan={velocityTab === 'variasi' ? 3 : 3} style={{ textAlign: 'center', padding: '40px', color: '#94a3b8' }}>
                        Tidak ada produk dalam kategori ini.
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
            <div style={{ padding: '16px 24px', borderTop: '1px solid #f1f5f9', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: '12px' }}>
                <button
                  onClick={() => setVelocityModalPage(p => Math.max(1, p - 1))}
                  disabled={velocityModalPage === 1}
                  className="db-filter-btn"
                  style={{ padding: '6px 12px', fontSize: '12px', opacity: velocityModalPage === 1 ? 0.5 : 1 }}
                >
                  Prev
                </button>
                <span style={{ fontSize: '13px', fontWeight: '600', color: '#475569' }}>
                  Halaman {velocityModalPage} dari {Math.max(1, Math.ceil(getProductsInVelocityCat(selectedVelocityCat, velocityTab).length / modalItemsPerPage))}
                </span>
                <button
                  onClick={() => setVelocityModalPage(p => Math.min(Math.ceil(getProductsInVelocityCat(selectedVelocityCat, velocityTab).length / modalItemsPerPage), p + 1))}
                  disabled={velocityModalPage >= Math.ceil(getProductsInVelocityCat(selectedVelocityCat, velocityTab).length / modalItemsPerPage)}
                  className="db-filter-btn"
                  style={{ padding: '6px 12px', fontSize: '12px', opacity: velocityModalPage >= Math.ceil(getProductsInVelocityCat(selectedVelocityCat, velocityTab).length / modalItemsPerPage) ? 0.5 : 1 }}
                >
                  Next
                </button>
              </div>
              <button
                onClick={() => setShowVelocityModal(false)}
                className="login-btn"
                style={{ padding: '8px 24px' }}
              >
                Tutup
              </button>
            </div>
          </div>
        </div>
      )}
    </>
  );
}
