"use client";

import { Barcode, Camera, CheckCircle2 } from "lucide-react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import { EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import {
  PO_RECEIVABLE,
  usePurchaseMutations,
  usePurchaseOrders,
  useWarehouseLocations,
  type PurchaseOrder,
} from "@/features/purchase/api";
import {
  BackLink,
  ErrorBanner,
  Field,
  FormSection,
  inputCls,
  LoadingCard,
  primaryBtn,
  secondaryBtn,
  todayISO,
} from "@/features/purchase/ui";
import { useIdempotencyKey } from "@/features/stock/queries";
import { errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { cn, formatNumber } from "@/lib/utils/format";

type ReceiveLine = {
  poItemId: string;
  sku: string;
  productName: string;
  variantName: string;
  barcode: string;
  orderedQty: number;
  previouslyAccepted: number;
  outstanding: number;
  currentReceived: number;
  damagedQty: number;
  rejectedQty: number;
};

function linesFor(po: PurchaseOrder | undefined): ReceiveLine[] {
  if (!po) return [];
  return po.items.map((it) => ({
    poItemId: it.id,
    sku: it.sku,
    productName: it.productName,
    variantName: it.variantName,
    barcode: it.barcode,
    orderedQty: it.orderedQty,
    previouslyAccepted: it.acceptedQty,
    outstanding: it.outstandingQty,
    currentReceived: it.outstandingQty,
    damagedQty: 0,
    rejectedQty: 0,
  }));
}

function lineProblem(l: ReceiveLine): string | null {
  if (l.damagedQty + l.rejectedQty > l.currentReceived) return "Rusak + ditolak melebihi jumlah diterima";
  if (l.currentReceived - l.damagedQty - l.rejectedQty > l.outstanding) return "Diterima baik melebihi sisa PO";
  return null;
}

/** Post a goods receiving (GRN) against an ordered purchase order, on its own page. */
export function GoodsReceivingFormView() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const canWrite = useCan("inventory:write");
  const ordersQuery = usePurchaseOrders();
  const locationsQuery = useWarehouseLocations();
  const { postGoodsReceiving } = usePurchaseMutations();
  const idem = useIdempotencyKey();

  const receivable = useMemo(
    () => (ordersQuery.data ?? []).filter((p) => PO_RECEIVABLE.includes(p.status)),
    [ordersQuery.data],
  );
  const [poId, setPoId] = useState(searchParams.get("po") ?? "");
  const po = receivable.find((p) => p.id === poId);
  const [lines, setLines] = useState<ReceiveLine[]>([]);
  const [receivingDate, setReceivingDate] = useState(todayISO());
  const [locationId, setLocationId] = useState("");
  const [scan, setScan] = useState("");
  const [photoNames, setPhotoNames] = useState<string[]>([]);
  const [notes, setNotes] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [posting, setPosting] = useState(false);

  // Default to the first receivable order, and (re)load its lines when it changes.
  useEffect(() => {
    if (!poId && receivable[0]) setPoId(receivable[0].id);
  }, [poId, receivable]);
  useEffect(() => {
    setLines(linesFor(po));
    setLocationId("");
    // Reload only when another order is chosen, not on every refetch of the list.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [po?.id]);

  const locations = (locationsQuery.data ?? []).filter((l) => !po || l.warehouseId === po.warehouseId);
  const totals = lines.reduce(
    (t, l) => ({
      received: t.received + l.currentReceived,
      damaged: t.damaged + l.damagedQty,
      rejected: t.rejected + l.rejectedQty,
      accepted: t.accepted + Math.max(0, l.currentReceived - l.damagedQty - l.rejectedQty),
    }),
    { received: 0, damaged: 0, rejected: 0, accepted: 0 },
  );
  const problems = lines.map(lineProblem);

  function updateLine(idx: number, patch: Partial<ReceiveLine>) {
    setLines((prev) => prev.map((l, i) => (i === idx ? { ...l, ...patch } : l)));
  }

  function handleScan(e: React.FormEvent) {
    e.preventDefault();
    const code = scan.trim().toLowerCase();
    if (!code) return;
    const idx = lines.findIndex((l) => l.barcode.toLowerCase() === code || l.sku.toLowerCase() === code);
    if (idx === -1) {
      setError(`Barcode / SKU "${scan}" tidak ada di PO ini.`);
      return;
    }
    setError(null);
    updateLine(idx, { currentReceived: lines[idx].currentReceived + 1 });
    setScan("");
  }

  async function handlePost() {
    setError(null);
    if (!po) {
      setError("Pilih Purchase Order yang akan diterima.");
      return;
    }
    const firstProblem = problems.findIndex(Boolean);
    if (firstProblem >= 0) {
      setError(`${lines[firstProblem].sku}: ${problems[firstProblem]}.`);
      return;
    }
    if (totals.received === 0) {
      setError("Masukkan minimal 1 unit barang diterima.");
      return;
    }
    setPosting(true);
    try {
      const res = await postGoodsReceiving({
        id: idem.key,
        poId: po.id,
        receivingDate,
        locationId,
        photoNames,
        notes,
        lines: lines.map((l) => ({
          poItemId: l.poItemId,
          currentReceived: l.currentReceived,
          damagedQty: l.damagedQty,
          rejectedQty: l.rejectedQty,
        })),
      });
      idem.renew();
      const g = res.receiving;
      const acc = g.lines.reduce((s, l) => s + l.acceptedQty, 0);
      const msg = res.replayed
        ? `${g.grnNumber} sudah pernah diposting; tidak ada penerimaan ganda.`
        : `${g.grnNumber} diposting: +${formatNumber(acc)} unit layak jual masuk ke stok ${g.warehouseCode}${
            acc > 0 ? " dan sinkronisasi stok ke marketplace dijadwalkan" : ""
          }.`;
      router.push(`/purchase/receiving/${g.id}?notice=${encodeURIComponent(msg)}`);
    } catch (err) {
      setError(errorMessage(err));
      setPosting(false);
    }
  }

  if (ordersQuery.isLoading) return <LoadingCard text="Memuat Purchase Order..." />;

  return (
    <div className="space-y-5">
      <BackLink href="/purchase/receiving" label="Kembali ke Goods Receiving" />
      <EnterprisePageHeader
        category="PURCHASE MANAGEMENT · GOODS RECEIVING"
        title="Terima Barang (GRN)"
        description="Catat penerimaan penuh atau sebagian. Barang layak jual masuk ke stok dan otomatis dikirim ke marketplace; barang rusak masuk ke stok rusak; barang ditolak tidak masuk stok. GRN yang sudah diposting bersifat final."
      />

      <ErrorBanner message={error} />
      {!canWrite && <ErrorBanner message="Anda tidak memiliki izin memposting penerimaan barang (inventory:write)." />}

      {receivable.length === 0 ? (
        <div className="rounded-xl border border-[#FDE68A] bg-[#FFFBEB] px-4 py-3 text-[13px] text-[#92400E]">
          Tidak ada PO yang siap diterima. Barang hanya bisa diterima dari PO berstatus <strong>ORDERED</strong> atau{" "}
          <strong>PARTIALLY RECEIVED</strong>.{" "}
          <Link href="/purchase/orders" className="font-bold underline">
            Lihat Purchase Orders
          </Link>
        </div>
      ) : (
        <>
          <FormSection title="Dokumen Penerimaan">
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
              <Field label="Purchase Order" required className="lg:col-span-2">
                <select value={poId} onChange={(e) => setPoId(e.target.value)} className={inputCls}>
                  {receivable.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.poNumber} — {p.supplierName} ({p.status.replace("_", " ")})
                    </option>
                  ))}
                </select>
              </Field>
              <Field label="Tanggal Terima" required>
                <input
                  type="date"
                  value={receivingDate}
                  onChange={(e) => setReceivingDate(e.target.value)}
                  className={inputCls}
                />
              </Field>
              <Field
                label="Lokasi Bin (opsional)"
                hint={locations.length === 0 ? "Belum ada lokasi bin di gudang ini." : undefined}
              >
                <select
                  value={locationId}
                  onChange={(e) => setLocationId(e.target.value)}
                  disabled={locations.length === 0}
                  className={inputCls}
                >
                  <option value="">— Tanpa lokasi bin —</option>
                  {locations.map((l) => (
                    <option key={l.id} value={l.id}>
                      {l.locationCode}
                      {l.zone ? ` (${l.zone})` : ""}
                    </option>
                  ))}
                </select>
              </Field>
              {po && (
                <p className="text-[12px] text-[#475569] sm:col-span-2 lg:col-span-4">
                  Gudang tujuan <strong className="font-mono text-[#0F172A]">{po.warehouseCode}</strong> · Estimasi tiba{" "}
                  {po.expectedDeliveryDate} ·{" "}
                  <Link href={`/purchase/orders/${po.id}`} className="font-semibold text-[#007AFF] hover:underline">
                    Lihat {po.poNumber}
                  </Link>
                </p>
              )}
            </div>
          </FormSection>

          <FormSection
            title="Pemeriksaan Barang"
            description="Isi jumlah yang datang, lalu pisahkan yang rusak dan yang ditolak. Diterima baik = datang − rusak − ditolak."
            actions={
              <form onSubmit={handleScan} className="flex gap-2">
                <div className="relative">
                  <Barcode className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[#64748B]" />
                  <input
                    value={scan}
                    onChange={(e) => setScan(e.target.value)}
                    placeholder="Scan barcode / ketik SKU, Enter"
                    className={cn(inputCls, "h-9 w-64 pl-9 font-mono text-[12px]")}
                  />
                </div>
                <button type="submit" className={cn(secondaryBtn, "h-9 px-3 text-[12px]")}>
                  +1
                </button>
              </form>
            }
          >
            <div className="space-y-3">
              {lines.map((l, idx) => {
                const accepted = Math.max(0, l.currentReceived - l.damagedQty - l.rejectedQty);
                const problem = problems[idx];
                return (
                  <div
                    key={l.poItemId}
                    className={cn(
                      "rounded-xl border p-3.5 text-[12.5px]",
                      problem ? "border-[#FECACA] bg-[#FEF2F2]/40" : "border-[#E6ECF5] bg-[#FAFBFD]",
                    )}
                  >
                    <div className="flex flex-wrap items-start justify-between gap-2">
                      <div className="min-w-0">
                        <p className="font-mono font-bold text-[#007AFF]">{l.sku}</p>
                        <p className="text-[#0F172A]">
                          {l.productName}
                          {l.variantName && <span className="text-[#64748B]"> · {l.variantName}</span>}
                        </p>
                        {l.barcode && <p className="font-mono text-[11px] text-[#94A3B8]">{l.barcode}</p>}
                      </div>
                      <p className="text-[11.5px] text-[#64748B]">
                        Dipesan <strong>{formatNumber(l.orderedQty)}</strong> · Sudah diterima{" "}
                        <strong>{formatNumber(l.previouslyAccepted)}</strong> · Sisa{" "}
                        <strong className="text-[#B45309]">{formatNumber(l.outstanding)}</strong>
                      </p>
                    </div>
                    <div className="mt-2.5 grid grid-cols-2 gap-2.5 sm:grid-cols-4">
                      <Field label="Datang">
                        <input
                          type="number"
                          min={0}
                          value={l.currentReceived}
                          onChange={(e) => updateLine(idx, { currentReceived: Math.max(0, Math.floor(Number(e.target.value))) })}
                          className={cn(inputCls, "h-9 font-bold")}
                        />
                      </Field>
                      <Field label="Rusak">
                        <input
                          type="number"
                          min={0}
                          value={l.damagedQty}
                          onChange={(e) => updateLine(idx, { damagedQty: Math.max(0, Math.floor(Number(e.target.value))) })}
                          className={cn(inputCls, "h-9 text-[#B45309]")}
                        />
                      </Field>
                      <Field label="Ditolak">
                        <input
                          type="number"
                          min={0}
                          value={l.rejectedQty}
                          onChange={(e) => updateLine(idx, { rejectedQty: Math.max(0, Math.floor(Number(e.target.value))) })}
                          className={cn(inputCls, "h-9 text-[#DC2626]")}
                        />
                      </Field>
                      <div className="flex flex-col justify-end">
                        <p className="text-[11px] font-semibold text-[#64748B]">Diterima baik</p>
                        <p className="text-[18px] font-extrabold text-[#059669]">+{formatNumber(accepted)}</p>
                      </div>
                    </div>
                    {problem && <p className="mt-2 text-[12px] font-semibold text-[#B91C1C]">{problem}</p>}
                  </div>
                );
              })}
            </div>
          </FormSection>

          <div className="grid gap-5 lg:grid-cols-3">
            <FormSection title="Bukti & Catatan" description="Hanya nama berkas foto yang dicatat.">
              <div className="space-y-4">
                <label className="flex cursor-pointer items-center gap-2 rounded-xl border border-dashed border-[#CBD5E1] bg-[#FAFBFD] px-3.5 py-2.5 text-[12.5px] text-[#475569] hover:border-[#007AFF]">
                  <Camera className="h-4 w-4 shrink-0 text-[#007AFF]" />
                  <span className="truncate">
                    {photoNames.length > 0 ? `${photoNames.length} foto: ${photoNames.join(", ")}` : "Foto kondisi barang / surat jalan..."}
                  </span>
                  <input
                    type="file"
                    multiple
                    accept="image/*"
                    className="sr-only"
                    onChange={(e) => setPhotoNames(Array.from(e.target.files ?? []).slice(0, 20).map((f) => f.name))}
                  />
                </label>
                <textarea
                  rows={3}
                  value={notes}
                  onChange={(e) => setNotes(e.target.value)}
                  placeholder="Nomor surat jalan, kondisi segel, nama kurir..."
                  className="w-full rounded-xl border border-[#CBD5E1] p-3 text-[13px]"
                />
              </div>
            </FormSection>

            <FormSection title="Ringkasan" description="Yang akan dicatat ke ledger saat diposting.">
              <div className="grid grid-cols-2 gap-3 text-center text-[12px]">
                {[
                  ["Datang", totals.received, "text-[#0F172A]"],
                  ["Diterima baik → stok", totals.accepted, "text-[#059669]"],
                  ["Rusak → stok rusak", totals.damaged, "text-[#B45309]"],
                  ["Ditolak → tidak masuk", totals.rejected, "text-[#DC2626]"],
                ].map(([k, v, c]) => (
                  <div key={k as string} className="rounded-xl bg-[#F8FAFC] p-3">
                    <p className="text-[#64748B]">{k}</p>
                    <p className={cn("mt-0.5 text-[18px] font-extrabold", c as string)}>{formatNumber(v as number)}</p>
                  </div>
                ))}
              </div>
            </FormSection>

            <FormSection title="Posting">
              <p className="text-[12.5px] text-[#475569]">
                Setelah diposting, GRN tidak bisa diedit. Koreksi dilakukan lewat penyesuaian stok di Inventory.
              </p>
              <div className="mt-4 flex flex-col gap-2">
                <button
                  type="button"
                  disabled={posting || !canWrite || !po}
                  onClick={() => void handlePost()}
                  className={cn(primaryBtn, "h-11")}
                >
                  <CheckCircle2 className="h-4 w-4" />
                  <span>{posting ? "Memposting..." : "Posting Penerimaan ke Stok"}</span>
                </button>
                <button type="button" onClick={() => router.push("/purchase/receiving")} className={secondaryBtn}>
                  Batal
                </button>
              </div>
            </FormSection>
          </div>
        </>
      )}
    </div>
  );
}
