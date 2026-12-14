"use client";

import { CheckCircle2, Edit3, ExternalLink, FileDown, Loader2, Paperclip, Send, Truck, XCircle } from "lucide-react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useState } from "react";
import { ConfirmDialog, EnterprisePageHeader, EnterpriseStatusBadge } from "@/components/enterprise/enterprise-ui";
import {
  PO_EDITABLE,
  PO_RECEIVABLE,
  useGoodsReceivings,
  usePurchaseMutations,
  usePurchaseOrder,
  useSupplier,
  type PurchaseOrder,
  type PurchaseOrderAction,
} from "@/features/purchase/api";
import { downloadPurchaseOrderPDF, resolvePOItemProductLinks } from "@/features/purchase/po-pdf";
import { BackLink, ErrorBanner, FormSection, LoadingCard, ProductThumb, primaryBtn, secondaryBtn } from "@/features/purchase/ui";
import { POAdditionalCosts } from "@/features/purchase/po-additional-costs";
import { approvalRequired, useApprovalPolicy } from "@/features/settings/approval-api";
import { errorMessage } from "@/lib/api/client";
import { useCan, useSession } from "@/lib/auth/session";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { cn, formatNumber } from "@/lib/utils/format";

const ACTION_COPY: Record<
  PurchaseOrderAction,
  { title: (po: PurchaseOrder) => string; description: (po: PurchaseOrder) => string; confirm: string }
> = {
  SUBMIT: {
    title: (po) => `Ajukan ${po.poNumber} untuk approval`,
    description: () => "PO akan menunggu persetujuan user lain dan tidak bisa disetujui oleh pembuatnya sendiri.",
    confirm: "Ajukan Approval",
  },
  APPROVE: {
    title: (po) => `Setujui ${po.poNumber}`,
    description: (po) => `Setujui pembelian senilai ${formatIDR(po.totalAmount)} dari ${po.supplierName}?`,
    confirm: "Setujui PO",
  },
  ORDER: {
    title: (po) => `Kirim ${po.poNumber} ke supplier`,
    description: (po) =>
      `PO dikirim ke ${po.supplierName}. Jumlah yang dipesan tercatat sebagai incoming stock, belum menambah stok fisik sampai barang diterima.`,
    confirm: "Kirim ke Supplier",
  },
  CANCEL: {
    title: (po) => `Batalkan ${po.poNumber}`,
    description: () => "PO yang dibatalkan tidak bisa diaktifkan kembali. Tuliskan alasan pembatalan.",
    confirm: "Batalkan PO",
  },
};

export function PurchaseOrderDetailView({ poId }: { poId: string }) {
  const searchParams = useSearchParams();
  const me = useSession();
  const canWrite = useCan("inventory:write");
  const poQuery = usePurchaseOrder(poId);
  const supplierQuery = useSupplier(poQuery.data?.supplierId);
  const receivingsQuery = useGoodsReceivings();
  const { purchaseOrderAction } = usePurchaseMutations();
  const poPolicy = useApprovalPolicy("PURCHASE_ORDER");

  const [notice, setNotice] = useState<string | null>(searchParams.get("notice"));
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState<PurchaseOrderAction | null>(null);
  const [busy, setBusy] = useState(false);
  const [exportingPdf, setExportingPdf] = useState(false);

  if (poQuery.isLoading) return <LoadingCard text="Memuat Purchase Order..." />;
  if (poQuery.isError || !poQuery.data) {
    return (
      <div className="space-y-4">
        <BackLink href="/purchase/orders" label="Kembali ke Purchase Orders" />
        <ErrorBanner message={poQuery.isError ? errorMessage(poQuery.error) : "Purchase Order tidak ditemukan."} />
      </div>
    );
  }

  const po = poQuery.data;
  const grns = (receivingsQuery.data ?? []).filter((g) => g.poId === po.id);
  const received = po.items.reduce((s, i) => s + i.acceptedQty + i.damagedQty + i.rejectedQty, 0);
  const ordered = po.items.reduce((s, i) => s + i.orderedQty, 0);
  const accepted = po.items.reduce((s, i) => s + i.acceptedQty, 0);
  const outstanding = po.items.reduce((s, i) => s + i.outstandingQty, 0);
  // Settings > Approval decides whether the PO waits for approval and whether
  // its creator may approve it.
  const needsApproval = approvalRequired(poPolicy, po.totalAmount);
  const isCreator = poPolicy.separate_approver && Boolean(po.createdBy) && po.createdBy === me.user_id;
  const canCancel = !["COMPLETED", "CANCELLED", "PARTIALLY_RECEIVED"].includes(po.status) && received === 0;

  async function runAction(action: PurchaseOrderAction, note: string) {
    setBusy(true);
    setError(null);
    try {
      const saved = await purchaseOrderAction(po.id, action, note);
      setNotice(`${saved.poNumber} sekarang berstatus ${saved.status.replace("_", " ")}.`);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
      setPending(null);
    }
  }

  return (
    <div className="space-y-5">
      <BackLink href="/purchase/orders" label="Kembali ke Purchase Orders" />
      <EnterprisePageHeader
        category="PURCHASE MANAGEMENT · PURCHASE ORDER"
        title={`${po.poNumber} · ${po.supplierName}`}
        description={`Store: ${po.storeId ? `${po.storeCode} (${po.storeName})` : "Semua Store"} · Gudang tujuan ${po.warehouseCode} · Order ${po.orderDate} · Estimasi tiba ${po.expectedDeliveryDate}`}
        actions={<EnterpriseStatusBadge status={po.status} />}
      />

      {notice && (
        <div className="flex items-center justify-between rounded-xl border border-[#BBF7D0] bg-[#F0FDF4] px-4 py-2.5 text-[13px] font-medium text-[#166534]">
          <span>{notice}</span>
          <button type="button" onClick={() => setNotice(null)} className="text-xs underline">
            Tutup
          </button>
        </div>
      )}
      <ErrorBanner message={error} />

      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          disabled={exportingPdf}
          onClick={async () => {
            setExportingPdf(true);
            setError(null);
            try {
              await downloadPurchaseOrderPDF(po, supplierQuery.data);
            } catch (err) {
              setError(`Gagal mengunduh PDF: ${errorMessage(err)}`);
            } finally {
              setExportingPdf(false);
            }
          }}
          className={secondaryBtn}
        >
          {exportingPdf ? <Loader2 className="h-4 w-4 animate-spin" /> : <FileDown className="h-4 w-4" />}
          <span>{exportingPdf ? "Menyiapkan PDF..." : "Unduh PDF"}</span>
        </button>
        {canWrite && (
          <>
          {PO_EDITABLE.includes(po.status) && (
            <Link href={`/purchase/orders/${po.id}/edit`} className={secondaryBtn}>
              <Edit3 className="h-4 w-4" />
              <span>Edit PO</span>
            </Link>
          )}
          {po.status === "DRAFT" && (
            <button type="button" disabled={busy} onClick={() => setPending("SUBMIT")} className={secondaryBtn}>
              <Send className="h-4 w-4" />
              <span>{needsApproval ? "Ajukan Approval" : "Ajukan & Setujui"}</span>
            </button>
          )}
          {(po.status === "DRAFT" || po.status === "PENDING_APPROVAL") && (
            <button
              type="button"
              disabled={busy || isCreator}
              onClick={() => setPending("APPROVE")}
              title={isCreator ? "Dual control: PO harus disetujui user lain" : undefined}
              className={cn(primaryBtn, "bg-[#15803D] hover:bg-[#166534]")}
            >
              <CheckCircle2 className="h-4 w-4" />
              <span>Setujui PO</span>
            </button>
          )}
          {po.status === "APPROVED" && (
            <button type="button" disabled={busy} onClick={() => setPending("ORDER")} className={primaryBtn}>
              <Send className="h-4 w-4" />
              <span>Kirim ke Supplier</span>
            </button>
          )}
          {PO_RECEIVABLE.includes(po.status) && (
            <Link href={`/purchase/receiving/new?po=${po.id}`} className={primaryBtn}>
              <Truck className="h-4 w-4" />
              <span>Terima Barang (GRN)</span>
            </Link>
          )}
          {canCancel && (
            <button
              type="button"
              disabled={busy}
              onClick={() => setPending("CANCEL")}
              className="inline-flex h-10 items-center gap-1.5 rounded-xl border border-[#FECACA] bg-[#FEF2F2] px-4 text-[13px] font-semibold text-[#B91C1C] hover:bg-[#FEE2E2] disabled:opacity-60"
            >
              <XCircle className="h-4 w-4" />
              <span>Batalkan PO</span>
            </button>
          )}
          {isCreator && (po.status === "DRAFT" || po.status === "PENDING_APPROVAL") && (
            <span className="text-[12px] text-[#64748B]">
              Anda pembuat PO ini; persetujuan harus dilakukan user lain (dual control).
            </span>
          )}
          </>
        )}
      </div>

      <div className="grid gap-5 lg:grid-cols-3">
        <FormSection title="Informasi PO">
          <dl className="space-y-2 text-[13px]">
            <div className="flex justify-between gap-3">
              <dt className="shrink-0 text-[#64748B]">Referensi Order</dt>
              <dd className="min-w-0 text-right font-semibold break-words text-[#0F172A]">
                {/^https?:\/\//i.test(po.orderReference) ? (
                  <a href={po.orderReference} target="_blank" rel="noopener noreferrer" className="break-all text-[#007AFF] hover:underline">
                    {po.orderReference}
                  </a>
                ) : (
                  po.orderReference || "—"
                )}
              </dd>
            </div>
            {[
              ["Supplier", po.supplierName],
              ["Peruntukan Store", po.storeId ? `${po.storeCode} — ${po.storeName}` : "Semua Store (Umum)"],
              ["Gudang Tujuan", po.warehouseCode],
              ["Tanggal Order", po.orderDate],
              ["Estimasi Tiba", po.expectedDeliveryDate],
              ["Dibuat oleh", po.createdByName || "—"],
              ["Disetujui oleh", po.approvedByName || "—"],
              ["Dikirim ke supplier", po.orderedAt ? new Date(po.orderedAt).toLocaleString("id-ID") : "—"],
            ].map(([k, v]) => (
              <div key={k} className="flex justify-between gap-3">
                <dt className="text-[#64748B]">{k}</dt>
                <dd className="text-right font-semibold text-[#0F172A]">{v}</dd>
              </div>
            ))}
          </dl>
          {po.attachmentName && (
            <p className="mt-3 inline-flex items-center gap-1.5 text-[12.5px] font-semibold text-[#004A99]">
              <Paperclip className="h-3.5 w-3.5" /> {po.attachmentName}
            </p>
          )}
          {po.notes && <p className="mt-3 rounded-xl bg-[#F8FAFC] p-3 text-[12.5px] text-[#334155]">{po.notes}</p>}
        </FormSection>

        <FormSection title="Progres Penerimaan">
          <div className="grid grid-cols-2 gap-3 text-center text-[12px]">
            {[
              ["Dipesan", ordered, "text-[#0F172A]"],
              ["Diterima baik", accepted, "text-[#059669]"],
              ["Rusak / ditolak", received - accepted, "text-[#DC2626]"],
              ["Sisa (incoming)", outstanding, "text-[#B45309]"],
            ].map(([k, v, c]) => (
              <div key={k as string} className="rounded-xl bg-[#F8FAFC] p-3">
                <p className="text-[#64748B]">{k}</p>
                <p className={cn("mt-0.5 text-[18px] font-extrabold", c as string)}>{formatNumber(v as number)}</p>
              </div>
            ))}
          </div>
        </FormSection>

        <FormSection title="Ringkasan Biaya">
          <div className="space-y-2 text-[13px]">
            <div className="flex justify-between">
              <span className="text-[#64748B]">Subtotal</span>
              <span className="font-semibold">{formatIDR(po.subtotal)}</span>
            </div>
            <div className="flex justify-between">
              <span className="text-[#64748B]">Diskon</span>
              <span className="text-[#DC2626]">− {formatIDR(po.discountAmount)}</span>
            </div>
            <div className="flex justify-between">
              <span className="text-[#64748B]">PPN ({po.taxPct}%)</span>
              <span>{formatIDR(po.taxAmount)}</span>
            </div>
            <div className="flex justify-between">
              <span className="text-[#64748B]">Ongkos Kirim</span>
              <span>{formatIDR(po.shippingCost)}</span>
            </div>
            <div className="flex justify-between border-t border-[#CBD5E1] pt-2 text-[15px] font-extrabold text-[#0B132B]">
              <span>Total</span>
              <span>{formatIDR(po.totalAmount)}</span>
            </div>
            {(po.additionalCostTotal ?? 0) > 0 && (
              <>
                <div className="flex justify-between">
                  <span className="text-[#64748B]">Biaya tambahan ({po.additionalCosts.length})</span>
                  <span>+ {formatIDR(po.additionalCostTotal)}</span>
                </div>
                <div className="flex justify-between rounded-lg bg-[#F1F5F9] px-2 py-1.5 text-[14px] font-extrabold text-[#0B132B]">
                  <span>Total + biaya tambahan</span>
                  <span>{formatIDR(po.landedTotal)}</span>
                </div>
              </>
            )}
          </div>
        </FormSection>
      </div>

      <POAdditionalCosts po={po} canWrite={canWrite} />

      <FormSection title={`Produk (${po.items.length} SKU)`}>
        <div className="overflow-x-auto">
          <table className="w-full min-w-[760px] text-left text-[12.5px]">
            <thead className="bg-[#F8FAFC] text-[11px] font-bold text-[#64748B] uppercase">
              <tr>
                <th className="px-3 py-2">Produk</th>
                <th className="px-3 py-2 text-right">Dipesan</th>
                <th className="px-3 py-2 text-right">Diterima</th>
                <th className="px-3 py-2 text-right">Rusak</th>
                <th className="px-3 py-2 text-right">Ditolak</th>
                <th className="px-3 py-2 text-right">Sisa</th>
                <th className="px-3 py-2 text-right">Harga</th>
                <th className="px-3 py-2 text-right">Total</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#F1F5F9]">
              {po.items.map((it) => {
                const links = resolvePOItemProductLinks(it, supplierQuery.data);
                return (
                <tr key={it.id}>
                  <td className="px-3 py-2.5">
                    <div className="flex items-center gap-3">
                      <ProductThumb src={it.imageUrl} alt={it.productName || it.sku} size={44} />
                      <div className="min-w-0">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <p className="font-mono font-bold text-[#007AFF]">{it.sku}</p>
                          {links.map((url, idx) => (
                            <a
                              key={`${url}-${idx}`}
                              href={url}
                              target="_blank"
                              rel="noopener noreferrer"
                              title={url}
                              className="inline-flex items-center gap-1 rounded-md border border-blue-200 bg-blue-50 px-1.5 py-0.5 text-[10.5px] font-semibold text-[#007AFF] hover:bg-blue-100"
                            >
                              <ExternalLink className="h-3 w-3 shrink-0" />
                              <span>Link Produk{links.length > 1 ? ` ${idx + 1}` : ""}</span>
                            </a>
                          ))}
                        </div>
                        <p className="text-[#0F172A]">{it.productName}</p>
                        {it.variantName && <p className="text-[11px] text-[#64748B]">Variasi: {it.variantName}</p>}
                      </div>
                    </div>
                  </td>
                  <td className="px-3 py-2 text-right font-semibold">{formatNumber(it.orderedQty)}</td>
                  <td className="px-3 py-2 text-right font-semibold text-[#059669]">{formatNumber(it.acceptedQty)}</td>
                  <td className="px-3 py-2 text-right text-[#B45309]">{formatNumber(it.damagedQty)}</td>
                  <td className="px-3 py-2 text-right text-[#DC2626]">{formatNumber(it.rejectedQty)}</td>
                  <td className="px-3 py-2 text-right font-semibold">{formatNumber(it.outstandingQty)}</td>
                  <td className="px-3 py-2 text-right">{formatIDR(it.unitCost)}</td>
                  <td className="px-3 py-2 text-right font-bold">{formatIDR(it.lineTotal)}</td>
                </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </FormSection>

      <div className="grid gap-5 lg:grid-cols-2">
        <FormSection title={`Penerimaan Barang (${grns.length} GRN)`}>
          {grns.length === 0 ? (
            <p className="rounded-xl border border-dashed border-[#CBD5E1] p-4 text-center text-[12.5px] text-[#64748B]">
              Belum ada barang diterima untuk PO ini.
            </p>
          ) : (
            <div className="space-y-2">
              {grns.map((g) => (
                <Link
                  key={g.id}
                  href={`/purchase/receiving/${g.id}`}
                  className="flex items-center justify-between rounded-xl border border-[#E6ECF5] px-3.5 py-2.5 hover:bg-[#F8FAFC]"
                >
                  <div>
                    <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{g.grnNumber}</p>
                    <p className="text-[11.5px] text-[#64748B]">{g.receivingDate}</p>
                  </div>
                  <span className="text-[12.5px] font-bold text-[#059669]">
                    +{formatNumber(g.lines.reduce((s, l) => s + l.acceptedQty, 0))} unit
                  </span>
                </Link>
              ))}
            </div>
          )}
        </FormSection>

        <FormSection title="Riwayat">
          {po.history.length === 0 ? (
            <p className="text-[12.5px] text-[#64748B]">Belum ada riwayat.</p>
          ) : (
            <ol className="ml-2 space-y-3 border-l border-[#CBD5E1] pl-4 text-[12.5px]">
              {po.history.map((h, i) => (
                <li key={`${h.at}-${i}`}>
                  <p className="font-bold text-[#0F172A]">{h.event}</p>
                  {h.detail && <p className="text-[#475569]">{h.detail}</p>}
                  <p className="text-[11px] text-[#94A3B8]">
                    {h.actor} · {new Date(h.at).toLocaleString("id-ID")}
                  </p>
                </li>
              ))}
            </ol>
          )}
        </FormSection>
      </div>

      <ConfirmDialog
        open={pending !== null}
        onClose={() => setPending(null)}
        title={pending === "SUBMIT" && !needsApproval ? `Ajukan & setujui ${po.poNumber}` : pending ? ACTION_COPY[pending].title(po) : ""}
        description={
          pending === "SUBMIT"
            ? needsApproval
              ? poPolicy.separate_approver
                ? "PO akan menunggu persetujuan user lain dan tidak bisa disetujui oleh pembuatnya sendiri."
                : "PO akan menunggu persetujuan."
              : poPolicy.enabled
                ? `Nilai PO di bawah batas approval (${formatIDR(poPolicy.threshold)}), jadi PO langsung disetujui dan siap dikirim ke supplier.`
                : "Approval PO tidak diwajibkan (Settings), jadi PO langsung disetujui dan siap dikirim ke supplier."
            : pending
              ? ACTION_COPY[pending].description(po)
              : ""
        }
        confirmLabel={pending === "SUBMIT" && !needsApproval ? "Ajukan & Setujui" : pending ? ACTION_COPY[pending].confirm : ""}
        tone={pending === "CANCEL" ? "danger" : "primary"}
        requireNote={pending === "CANCEL"}
        notePlaceholder="Alasan pembatalan..."
        onConfirm={(note) => {
          if (pending) void runAction(pending, note);
        }}
      />
    </div>
  );
}
