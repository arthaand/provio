"use client";
import { useAuth } from '@/features/insight/auth-context';
import React, { useState, useEffect } from 'react';
import Topbar from '@/features/insight/components/Topbar';

export default function ProcessingTimePage() {
   const { authFetch } = useAuth();
   const [p95Data, setP95Data] = useState<any[]>([]);
   const [shippingData, setShippingData] = useState<any[]>([]);
   const [loading, setLoading] = useState(true);

   // Table 1 States (P95)
   const [p95Search, setP95Search] = useState('');
   const [p95Page, setP95Page] = useState(1);
   const [p95Sort, setP95Sort] = useState({ key: 'p95_time', direction: 'desc' });
   const [isExportingP95, setIsExportingP95] = useState(false);

   // Table 2 States (Shipping)
   const [shipSearch, setShipSearch] = useState('');
   const [shipPage, setShipPage] = useState(1);
   const [shipSort, setShipSort] = useState({ key: 'shipping_time', direction: 'desc' });
   const [isExportingShip, setIsExportingShip] = useState(false);

   const itemsPerPage = 10;

   useEffect(() => {
      const fetchData = async () => {
         try {
            const [p95Res, shipRes] = await Promise.all([
               authFetch('/api/v1/insight/opscore/p95'),
               authFetch('/api/v1/insight/opscore/shipping')
            ]);
            const [p95Json, shipJson] = await Promise.all([p95Res.json(), shipRes.json()]);
            setP95Data(Array.isArray(p95Json) ? p95Json : []);
            setShippingData(Array.isArray(shipJson) ? shipJson : []);
         } catch (err: any) {
            console.error(err);
         } finally {
            setLoading(false);
         }
      };
      fetchData();
   }, []);

   const handleSort = (table: any, key: any) => {
      if (table === 'p95') {
         let direction = 'asc';
         if (p95Sort.key === key && p95Sort.direction === 'asc') direction = 'desc';
         setP95Sort({ key, direction });
         setP95Page(1);
      } else {
         let direction = 'asc';
         if (shipSort.key === key && shipSort.direction === 'asc') direction = 'desc';
         setShipSort({ key, direction });
         setShipPage(1);
      }
   };

   const downloadP95CSV = () => {
      if (!p95Data.length) return;
      setIsExportingP95(true);
      setTimeout(() => {
         const headers = ["Nama Produk", "P95 Time (Jam)"];
         const rows = p95Data.map(item => [item.nama_produk, item.p95_time.toFixed(2)]);
         const csvContent = "data:text/csv;charset=utf-8," + headers.join(",") + "\n" + rows.map(e => e.join(",")).join("\n");
         const link = document.createElement("a");
         link.setAttribute("href", encodeURI(csvContent));
         link.setAttribute("download", "p95_performance.csv");
         link.click();
         setIsExportingP95(false);
      }, 800);
   };

   const downloadShipCSV = () => {
      if (!shippingData.length) return;
      setIsExportingShip(true);
      setTimeout(() => {
         const headers = ["Kota Tujuan", "Avg Shipping Time (Jam)"];
         const rows = shippingData.map(item => [item.kota, item.shipping_time.toFixed(2)]);
         const csvContent = "data:text/csv;charset=utf-8," + headers.join(",") + "\n" + rows.map(e => e.join(",")).join("\n");
         const link = document.createElement("a");
         link.setAttribute("href", encodeURI(csvContent));
         link.setAttribute("download", "city_shipping_time.csv");
         link.click();
         setIsExportingShip(false);
      }, 800);
   };

   // Filter & Sort P95
   const filteredP95 = p95Data.filter(item => item.nama_produk.toLowerCase().includes(p95Search.toLowerCase()));
   const sortedP95 = [...filteredP95].sort((a, b) => {
      if (a[p95Sort.key] < b[p95Sort.key]) return p95Sort.direction === 'asc' ? -1 : 1;
      if (a[p95Sort.key] > b[p95Sort.key]) return p95Sort.direction === 'asc' ? 1 : -1;
      return 0;
   });
   const currentP95 = sortedP95.slice((p95Page - 1) * itemsPerPage, p95Page * itemsPerPage);
   const totalP95Pages = Math.ceil(sortedP95.length / itemsPerPage);

   // Filter & Sort Ship
   const filteredShip = shippingData.filter(item => item.kota.toLowerCase().includes(shipSearch.toLowerCase()));
   const sortedShip = [...filteredShip].sort((a, b) => {
      if (a[shipSort.key] < b[shipSort.key]) return shipSort.direction === 'asc' ? -1 : 1;
      if (a[shipSort.key] > b[shipSort.key]) return shipSort.direction === 'asc' ? 1 : -1;
      return 0;
   });
   const currentShip = sortedShip.slice((shipPage - 1) * itemsPerPage, shipPage * itemsPerPage);
   const totalShipPages = Math.ceil(sortedShip.length / itemsPerPage);

   return (
      <>
         <Topbar title="Waktu Proses dan Pengiriman ⏱️" subtitle="Analisa P95 per produk dan rata-rata pengiriman ke berbagai kota." />
         <div style={{ padding: '24px' }}>

            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '24px' }}>
               {/* P95 Performance */}
               <div className="chart-card" style={{ padding: '0', overflow: 'hidden', display: 'flex', flexDirection: 'column' }}>
                  <div style={{ padding: '20px', borderBottom: '1px solid #f1f5f9', background: '#f8fafc', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                     <h3 style={{ fontSize: '15px', fontWeight: '800', margin: 0 }}>P95 Durasi Pemrosesan Produk</h3>
                     <div style={{ display: 'flex', gap: '10px', alignItems: 'center' }}>
                        <input
                           type="text"
                           placeholder="Cari produk..."
                           value={p95Search}
                           onChange={(e) => { setP95Search(e.target.value); setP95Page(1); }}
                           style={{ width: '180px', padding: '8px 12px', borderRadius: '8px', border: '1px solid #e2e8f0', fontSize: '13px' }}
                        />
                        <button
                           onClick={downloadP95CSV}
                           disabled={isExportingP95}
                           style={{
                              padding: '6px 12px',
                              fontSize: '12px',
                              background: isExportingP95 ? '#f1f5f9' : 'transparent',
                              color: isExportingP95 ? '#94a3b8' : '#64748b',
                              border: '1px solid #e2e8f0',
                              borderRadius: '8px',
                              fontWeight: '600',
                              cursor: isExportingP95 ? 'not-allowed' : 'pointer',
                              display: 'flex',
                              alignItems: 'center',
                              gap: '6px',
                              transition: 'all 0.2s ease'
                           }}
                           onMouseEnter={(e) => { if (!isExportingP95) { e.currentTarget.style.borderColor = '#2563eb'; e.currentTarget.style.color = '#2563eb'; } }}
                           onMouseLeave={(e) => { if (!isExportingP95) { e.currentTarget.style.borderColor = '#e2e8f0'; e.currentTarget.style.color = '#64748b'; } }}
                        >
                           {isExportingP95 ? '...' : '📥 CSV'}
                        </button>
                     </div>
                  </div>
                  <div style={{ flex: 1, overflowY: 'auto' }}>
                     <table className="stack-table sku-table">
                        <thead>
                           <tr>
                              <th onClick={() => handleSort('p95', 'nama_produk')} style={{ cursor: 'pointer' }}>
                                 Nama Produk {p95Sort.key === 'nama_produk' && (p95Sort.direction === 'asc' ? '↑' : '↓')}
                              </th>
                              <th onClick={() => handleSort('p95', 'p95_time')} style={{ textAlign: 'right', cursor: 'pointer' }}>
                                 P95 (Jam) {p95Sort.key === 'p95_time' && (p95Sort.direction === 'asc' ? '↑' : '↓')}
                              </th>
                           </tr>
                        </thead>
                        <tbody>
                           {loading ? (
                              <tr><td colSpan={2} style={{ textAlign: 'center', padding: '20px' }}>Loading...</td></tr>
                           ) : currentP95.length === 0 ? (
                              <tr><td colSpan={2} style={{ textAlign: 'center', padding: '20px' }}>Data tidak ditemukan.</td></tr>
                           ) : (
                              currentP95.map((item, i) => (
                                 <tr key={i}>
                                    <td style={{ fontSize: '12px', fontWeight: '600' }}>{item.nama_produk}</td>
                                    <td style={{ textAlign: 'right', fontWeight: '800', color: item.p95_time > 48 ? '#ef4444' : '#3b82f6' }}>
                                       {item.p95_time.toFixed(1)}h
                                    </td>
                                 </tr>
                              ))
                           )}
                        </tbody>
                     </table>
                  </div>
                  {/* Pagination P95 */}
                  {totalP95Pages > 1 && (
                     <div style={{ padding: '12px 20px', borderTop: '1px solid #f1f5f9', background: '#f8fafc', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                        <span style={{ fontSize: '11px', color: '#64748b' }}>Hal {p95Page} dari {totalP95Pages}</span>
                        <div style={{ display: 'flex', gap: '6px' }}>
                           <button onClick={() => setP95Page(p => Math.max(1, p - 1))} disabled={p95Page === 1} style={{ padding: '4px 8px', borderRadius: '6px', border: '1px solid #e2e8f0', background: 'white', cursor: p95Page === 1 ? 'not-allowed' : 'pointer', fontSize: '11px' }}>Prev</button>
                           <button onClick={() => setP95Page(p => Math.min(totalP95Pages, p + 1))} disabled={p95Page >= totalP95Pages} style={{ padding: '4px 8px', borderRadius: '6px', border: '1px solid #e2e8f0', background: 'white', cursor: p95Page >= totalP95Pages ? 'not-allowed' : 'pointer', fontSize: '11px' }}>Next</button>
                        </div>
                     </div>
                  )}
               </div>

               {/* City Shipping */}
               <div className="chart-card" style={{ padding: '0', overflow: 'hidden', display: 'flex', flexDirection: 'column' }}>
                  <div style={{ padding: '20px', borderBottom: '1px solid #f1f5f9', background: '#f8fafc', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                     <h3 style={{ fontSize: '15px', fontWeight: '800', margin: 0 }}>Rata-rata Pengiriman Kota</h3>
                     <div style={{ display: 'flex', gap: '10px', alignItems: 'center' }}>
                        <input
                           type="text"
                           placeholder="Cari kota..."
                           value={shipSearch}
                           onChange={(e) => { setShipSearch(e.target.value); setShipPage(1); }}
                           style={{ width: '150px', padding: '8px 12px', borderRadius: '8px', border: '1px solid #e2e8f0', fontSize: '13px' }}
                        />
                        <button
                           onClick={downloadShipCSV}
                           disabled={isExportingShip}
                           style={{
                              padding: '6px 12px',
                              fontSize: '12px',
                              background: isExportingShip ? '#f1f5f9' : 'transparent',
                              color: isExportingShip ? '#94a3b8' : '#64748b',
                              border: '1px solid #e2e8f0',
                              borderRadius: '8px',
                              fontWeight: '600',
                              cursor: isExportingShip ? 'not-allowed' : 'pointer',
                              display: 'flex',
                              alignItems: 'center',
                              gap: '6px',
                              transition: 'all 0.2s ease'
                           }}
                           onMouseEnter={(e) => { if (!isExportingShip) { e.currentTarget.style.borderColor = '#2563eb'; e.currentTarget.style.color = '#2563eb'; } }}
                           onMouseLeave={(e) => { if (!isExportingShip) { e.currentTarget.style.borderColor = '#e2e8f0'; e.currentTarget.style.color = '#64748b'; } }}
                        >
                           {isExportingShip ? '...' : '📥 CSV'}
                        </button>
                     </div>
                  </div>
                  <div style={{ flex: 1, overflowY: 'auto' }}>
                     <table className="stack-table sku-table">
                        <thead>
                           <tr>
                              <th onClick={() => handleSort('ship', 'kota')} style={{ cursor: 'pointer' }}>
                                 Kota Tujuan {shipSort.key === 'kota' && (shipSort.direction === 'asc' ? '↑' : '↓')}
                              </th>
                              <th onClick={() => handleSort('ship', 'shipping_time')} style={{ textAlign: 'right', cursor: 'pointer' }}>
                                 Pengiriman (Jam) {shipSort.key === 'shipping_time' && (shipSort.direction === 'asc' ? '↑' : '↓')}
                              </th>
                           </tr>
                        </thead>
                        <tbody>
                           {loading ? (
                              <tr><td colSpan={2} style={{ textAlign: 'center', padding: '20px' }}>Loading...</td></tr>
                           ) : currentShip.length === 0 ? (
                              <tr><td colSpan={2} style={{ textAlign: 'center', padding: '20px' }}>Data tidak ditemukan.</td></tr>
                           ) : (
                              currentShip.map((item, i) => (
                                 <tr key={i}>
                                    <td style={{ fontSize: '12px', fontWeight: '600' }}>{item.kota}</td>
                                    <td style={{ textAlign: 'right', fontWeight: '800', color: item.shipping_time > 72 ? '#f59e0b' : '#10b981' }}>
                                       {item.shipping_time.toFixed(1)}h
                                    </td>
                                 </tr>
                              ))
                           )}
                        </tbody>
                     </table>
                  </div>
                  {/* Pagination Shipping */}
                  {totalShipPages > 1 && (
                     <div style={{ padding: '12px 20px', borderTop: '1px solid #f1f5f9', background: '#f8fafc', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                        <span style={{ fontSize: '11px', color: '#64748b' }}>Hal {shipPage} dari {totalShipPages}</span>
                        <div style={{ display: 'flex', gap: '6px' }}>
                           <button onClick={() => setShipPage(p => Math.max(1, p - 1))} disabled={shipPage === 1} style={{ padding: '4px 8px', borderRadius: '6px', border: '1px solid #e2e8f0', background: 'white', cursor: shipPage === 1 ? 'not-allowed' : 'pointer', fontSize: '11px' }}>Prev</button>
                           <button onClick={() => setShipPage(p => Math.min(totalShipPages, p + 1))} disabled={shipPage >= totalShipPages} style={{ padding: '4px 8px', borderRadius: '6px', border: '1px solid #e2e8f0', background: 'white', cursor: shipPage >= totalShipPages ? 'not-allowed' : 'pointer', fontSize: '11px' }}>Next</button>
                        </div>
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
