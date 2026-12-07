"use client";
import SalesProDetailView from '@/features/insight/components/SalesProDetailView';

export default function TerlarisVariasiPage() {
  const columns = [
    { key: 'rank_variasi', label: 'Peringkat' },
    { key: 'nama_produk', label: 'Produk' },
    { key: 'nama_variasi', label: 'Variasi' },
    { key: 'sku_induk', label: 'SKU Induk' },
    { key: 'total_terjual', label: 'Terjual' },
    { key: 'revenue', label: 'Revenue', isCurrency: true },
    { key: 'persentase_terjual_pct', label: 'Kontribusi Penjualan (%)' },
    { key: 'persentase_revenue_pct', label: 'Kontribusi Revenue (%)' },
  ];

  return <SalesProDetailView
    title="Terlaris Berdasarkan SKU Variasi"
    dataKey="variasi_terlaris"
    columns={columns}
    initialSort={{ key: 'revenue', direction: 'desc' }}
  />;
}
