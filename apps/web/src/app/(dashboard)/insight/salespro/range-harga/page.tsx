"use client";
import SalesProDetailView from '@/features/insight/components/SalesProDetailView';

export default function RangeHargaPage() {
  const columns = [
    { key: 'range_harga', label: 'Range Harga' },
    { key: 'total_terjual', label: 'Total Terjual' },
    { key: 'total_order', label: 'Total Pesanan' },
    { key: 'revenue', label: 'Revenue', isCurrency: true },
    { key: 'kontribusi_revenue_pct', label: 'Kontribusi %' },
  ];

  return <SalesProDetailView title="Distribusi Harga" dataKey="range_harga" columns={columns} />;
}
