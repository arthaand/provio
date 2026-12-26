"use client";

import { ExternalLink } from "lucide-react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useState } from "react";
import { EnterprisePageHeader, EnterpriseStatusBadge } from "@/components/enterprise/enterprise-ui";
import { useGoodsReceiving } from "@/features/purchase/api";
import { BackLink, ErrorBanner, FormSection, LoadingCard } from "@/features/purchase/ui";
import { errorMessage } from "@/lib/api/client";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { cn, formatNumber } from "@/lib/utils/format";

export function GoodsReceivingDetailView({ grnId }: { grnId: string }) {
  const searchParams = useSearchParams();
  const grnQuery = useGoodsReceiving(grnId);
  const [notice, setNotice] = useState<string | null>(searchParams.get("notice"));

  if (grnQuery.isLoading) return <LoadingCard text="Memuat penerimaan barang..." />;
  if (grnQuery.isError || !grnQuery.data) {
    return (
      <div className="space-y-4">
        <BackLink href="/purchase/receiving" label="Kembali ke Goods Receiving" />
        <ErrorBanner message={grnQuery.isError ? errorMessage(grnQuery.error) : "GRN tidak ditemukan."} />
      </div>
    );
  }
  const g = grnQuery.data;
  const sum = (f: (l: (typeof g.lines)[number]) => number) => g.lines.reduce((s, l) => s + f(l), 0);

  return (
    <div className="space-y-5">
      <BackLink href="/purchase/receiving" label="Kembali ke Goods Receiving" />
      <EnterprisePageHeader
        category="PURCHASE MANAGEMENT · GOODS RECEIVING"
        title={`${g.grnNumber} · ${g.supplierName}`}
        description={`Diterima ${g.receivingDate} di ${g.warehouseCode}${g.binLocation ? ` (bin ${g.binLocation})` : ""} · oleh ${g.receivedByName || "—"}`}
        actions={<EnterpriseStatusBadge status={g.status} />}
      />

      {notice && (
        <div className="flex items-center justify-between rounded-xl border border-[#BBF7D0] bg-[#F0FDF4] px-4 py-2.5 text-[13px] font-medium text-[#166534]">
          <span>{notice}</span>
          <button type="button" onClick={() => setNotice(null)} className="text-xs underline">
            Tutup
          </button>
        </div>
      )}

      <div className="grid gap-5 lg:grid-cols-3">
        <FormSection title="Dokumen">
          <dl className="space-y-2 text-[13px]">
            <div className="flex justify-between gap-3">
              <dt className="text-[#64748B]">Purchase Order</dt>
              <dd>
                <Link
                  href={`/purchase/orders/${g.poId}`}
                  className="inline-flex items-center gap-1 font-mono font-bold text-[#007AFF] hover:underline"
                >
                  {g.poNumber}
                  <ExternalLink className="h-3 w-3" />
                </Link>
              </dd>
            </div>
            <div className="flex justify-between gap-3">
              <dt className="text-[#64748B]">Gudang Tujuan</dt>
              <dd className="text-right font-mono font-semibold text-[#0F172A]">
                {Array.from(new Set(g.lines.map((l) => l.warehouseCode || g.warehouseCode).filter(Boolean))).join(", ") ||
                  g.warehouseCode ||
                  "—"}
                {g.binLocation ? ` · Bin ${g.binLocation}` : ""}
              </dd>
            </div>
            <div className="flex justify-between gap-3">
              <dt className="text-[#64748B]">Diposting</dt>
              <dd className="font-semibold">{g.postedAt ? new Date(g.postedAt).toLocaleString("id-ID") : "—"}</dd>
            </div>
            <div className="flex justify-between gap-3">
              <dt className="text-[#64748B]">Referensi ledger</dt>
              <dd className="font-mono font-semibold">{g.ledgerEntryRef || "—"}</dd>
            </div>
            <div className="flex justify-between gap-3">
              <dt className="text-[#64748B]">Sinkronisasi marketplace</dt>
              <dd className="font-semibold">{g.syncTriggered ? "Dijadwalkan" : "Tidak perlu (tidak ada stok baru)"}</dd>
            </div>
          </dl>
          {g.photoNames.length > 0 && (
            <p className="mt-3 text-[12px] text-[#475569]">
              <strong>Foto ({g.photoNames.length}):</strong> {g.photoNames.join(", ")}
            </p>
          )}
          {g.notes && <p className="mt-3 rounded-xl bg-[#F8FAFC] p-3 text-[12.5px] text-[#334155]">{g.notes}</p>}
        </FormSection>

        <FormSection title="Ringkasan" className="lg:col-span-2">
          <div className="grid grid-cols-2 gap-3 text-center text-[12px] sm:grid-cols-4">
            {[
              ["Datang", sum((l) => l.currentReceived), "text-[#0F172A]"],
              ["Diterima baik", sum((l) => l.acceptedQty), "text-[#059669]"],
              ["Rusak", sum((l) => l.damagedQty), "text-[#B45309]"],
              ["Ditolak", sum((l) => l.rejectedQty), "text-[#DC2626]"],
            ].map(([k, v, c]) => (
              <div key={k as string} className="rounded-xl bg-[#F8FAFC] p-3">
                <p className="text-[#64748B]">{k}</p>
                <p className={cn("mt-0.5 text-[20px] font-extrabold", c as string)}>{formatNumber(v as number)}</p>
              </div>
            ))}
          </div>
          <p className="mt-3 text-[12px] text-[#64748B]">
            GRN yang sudah diposting bersifat final. Koreksi stok dilakukan lewat penyesuaian di halaman Inventory.
          </p>
        </FormSection>
      </div>

      <FormSection title={`Rincian (${g.lines.length} SKU)`}>
        <div className="overflow-x-auto">
          <table className="w-full min-w-[760px] text-left text-[12.5px]">
            <thead className="bg-[#F8FAFC] text-[11px] font-bold text-[#64748B] uppercase">
              <tr>
                <th className="px-3 py-2">Produk</th>
                <th className="px-3 py-2">Gudang / Bin</th>
                <th className="px-3 py-2 text-right">Dipesan</th>
                <th className="px-3 py-2 text-right">Sebelumnya</th>
                <th className="px-3 py-2 text-right">Datang</th>
                <th className="px-3 py-2 text-right">Rusak</th>
                <th className="px-3 py-2 text-right">Ditolak</th>
                <th className="px-3 py-2 text-right">Diterima baik</th>
                <th className="px-3 py-2 text-right">Sisa PO</th>
                <th className="px-3 py-2 text-right">Nilai diterima</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#F1F5F9]">
              {g.lines.map((l) => (
                <tr key={l.id}>
                  <td className="px-3 py-2">
                    <p className="font-mono font-bold text-[#007AFF]">{l.sku}</p>
                    <p className="text-[#0F172A]">{l.productName}</p>
                    {l.variantName && <p className="text-[11px] text-[#64748B]">Variasi: {l.variantName}</p>}
                  </td>
                  <td className="px-3 py-2">
                    <span className="font-mono font-semibold text-[#0F172A]">
                      {l.warehouseCode || g.warehouseCode || "—"}
                    </span>
                    {(l.binLocation || g.binLocation) && (
                      <p className="font-mono text-[11px] text-[#64748B]">Bin: {l.binLocation || g.binLocation}</p>
                    )}
                  </td>
                  <td className="px-3 py-2 text-right">{formatNumber(l.orderedQty)}</td>
                  <td className="px-3 py-2 text-right text-[#64748B]">{formatNumber(l.previouslyReceived)}</td>
                  <td className="px-3 py-2 text-right font-semibold">{formatNumber(l.currentReceived)}</td>
                  <td className="px-3 py-2 text-right text-[#B45309]">{formatNumber(l.damagedQty)}</td>
                  <td className="px-3 py-2 text-right text-[#DC2626]">{formatNumber(l.rejectedQty)}</td>
                  <td className="px-3 py-2 text-right font-extrabold text-[#059669]">+{formatNumber(l.acceptedQty)}</td>
                  <td className="px-3 py-2 text-right">{formatNumber(l.outstandingQty)}</td>
                  <td className="px-3 py-2 text-right font-semibold">{formatIDR(l.acceptedQty * l.unitCost)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </FormSection>
    </div>
  );
}
