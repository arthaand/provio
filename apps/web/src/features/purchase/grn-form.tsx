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
import { ProductThumb, BackLink, ErrorBanner, Field, FormSection, inputCls, LoadingCard, primaryBtn, secondaryBtn, todayISO } from "@/features/purchase/ui";
import { useIdempotencyKey, useWarehouses } from "@/features/stock/queries";
import { errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { usePurchaseStore } from "@/lib/enterprise/purchase-store";
import { cn, formatNumber } from "@/lib/utils/format";

type ReceiveLine = {
  poItemId: string;
  variantId: string;
  parentSku: string;
  parentImageUrl: string;
  imageUrl: string;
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
  warehouseId: string;
  locationId: string;
};

function linesFor(po: PurchaseOrder | undefined): ReceiveLine[] {
  if (!po) return [];
  return po.items.map((it) => ({
    poItemId: it.id,
    variantId: it.variantId,
    parentSku: it.parentSku || "",
    parentImageUrl: it.parentImageUrl || it.imageUrl || "",
    imageUrl: it.imageUrl || it.parentImageUrl || "",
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
    warehouseId: po.warehouseId,
    locationId: "",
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
  const warehousesQuery = useWarehouses();
  const locationsQuery = useWarehouseLocations();
  const { centralInventory } = usePurchaseStore();
  const warehouses = warehousesQuery.data ?? [];
  const productById = useMemo(() => new Map(centralInventory.map((p) => [p.id, p])), [centralInventory]);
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
  const [binMode, setBinMode] = useState<"ALL" | "PER_LINE">("ALL");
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

  const lineGroups = useMemo(() => {
    const map = new Map<
      string,
      { parentKey: string; productName: string; imageUrl: string; entries: { line: ReceiveLine; idx: number }[] }
    >();
    lines.forEach((line, idx) => {
      const master = productById.get(line.variantId);
      const parentKey = line.parentSku || master?.parentSku || line.productName || line.sku;
      const img = line.parentImageUrl || line.imageUrl || master?.parentImageUrl || master?.imageUrl || "";
      const existing = map.get(parentKey);
      if (existing) {
        if (!existing.imageUrl && img) existing.imageUrl = img;
        existing.entries.push({ line, idx });
      } else {
        map.set(parentKey, {
          parentKey,
          productName: master?.productName || line.productName,
          imageUrl: img,
          entries: [{ line, idx }],
        });
      }
    });
    return Array.from(map.values());
  }, [lines, productById]);

  function applyGroupLocation(indices: number[], whId: string, locId: string) {
    const idxSet = new Set(indices);
    setLines((prev) =>
      prev.map((l, i) => (idxSet.has(i) ? { ...l, warehouseId: whId, locationId: locId } : l)),
    );
  }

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
    if (binMode === "ALL") {
      if (locations.length > 0 && !locationId) {
        setError("Pilih Lokasi Bin untuk semua SKU terlebih dahulu.");
        return;
      }
    } else {
      for (const l of lines) {
        if (l.currentReceived <= 0) continue;
        const targetWh = l.warehouseId || po.warehouseId;
        const whBins = (locationsQuery.data ?? []).filter((loc) => loc.warehouseId === targetWh);
        if (whBins.length > 0 && !l.locationId) {
          setError(`${l.sku}: Lokasi Bin wajib diisi pada mode per masing-masing SKU.`);
          return;
        }
      }
    }
    setPosting(true);
    try {
      const res = await postGoodsReceiving({
        id: idem.key,
        poId: po.id,
        receivingDate,
        locationId: binMode === "ALL" ? locationId : "",
        photoNames,
        notes,
        lines: lines.map((l) => ({
          poItemId: l.poItemId,
          currentReceived: l.currentReceived,
          damagedQty: l.damagedQty,
          rejectedQty: l.rejectedQty,
          warehouseId: binMode === "ALL" ? po.warehouseId : l.warehouseId || po.warehouseId,
          locationId: binMode === "ALL" ? locationId : l.locationId,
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
              <Field label="Penempatan Gudang & Lokasi Bin" required>
                <div className="inline-flex h-10 w-full rounded-xl border border-[#CBD5E1] bg-[#F8FAFC] p-0.5 text-[12px] font-semibold">
                  <button
                    type="button"
                    onClick={() => setBinMode("ALL")}
                    className={cn(
                      "flex-1 rounded-lg px-2 transition cursor-pointer",
                      binMode === "ALL" ? "bg-[#007AFF] text-white shadow-2xs" : "text-[#475569] hover:text-[#0F172A]",
                    )}
                  >
                    Semua SKU Sama
                  </button>
                  <button
                    type="button"
                    onClick={() => setBinMode("PER_LINE")}
                    className={cn(
                      "flex-1 rounded-lg px-2 transition cursor-pointer",
                      binMode === "PER_LINE" ? "bg-[#007AFF] text-white shadow-2xs" : "text-[#475569] hover:text-[#0F172A]",
                    )}
                  >
                    Per Masing-Masing SKU
                  </button>
                </div>
              </Field>
              {binMode === "ALL" && (
                <Field label={locations.length > 0 ? "Lokasi Bin (Semua SKU)" : "Lokasi Bin (opsional)"} required={locations.length > 0}>
                  <select
                    value={locationId}
                    onChange={(e) => setLocationId(e.target.value)}
                    disabled={locations.length === 0}
                    className={inputCls}
                  >
                    <option value="">{locations.length === 0 ? "— Tanpa lokasi bin —" : "Pilih Lokasi Bin..."}</option>
                    {locations.map((l) => (
                      <option key={l.id} value={l.id}>
                        {l.locationCode}
                        {l.zone ? ` (${l.zone})` : ""}
                      </option>
                    ))}
                  </select>
                  {locations.length === 0 && (
                    <p className="mt-1 text-[11px] text-[#64748B]">
                      Belum ada lokasi bin di gudang {po?.warehouseCode || "ini"}.{" "}
                      <Link href="/warehouse-locations" className="font-semibold text-[#007AFF] hover:underline">
                        Buat di Warehouse Locations
                      </Link>
                    </p>
                  )}
                </Field>
              )}
              {po && (
                <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] px-3 py-2 text-[12px] text-[#475569] sm:col-span-2 lg:col-span-4">
                  <span>
                    Gudang tujuan:{" "}
                    <strong className="font-mono text-[#0F172A]">{po.warehouseCode || "Belum diatur di PO"}</strong> ·
                    Estimasi tiba <strong className="text-[#0F172A]">{po.expectedDeliveryDate}</strong>
                  </span>
                  <Link href={`/purchase/orders/${po.id}`} className="font-semibold text-[#007AFF] hover:underline">
                    Lihat {po.poNumber}
                  </Link>
                </div>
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
              {lineGroups.map((grp) => {
                const grpAccepted = grp.entries.reduce(
                  (s, { line: l }) => s + Math.max(0, l.currentReceived - l.damagedQty - l.rejectedQty),
                  0,
                );
                const firstWh = grp.entries[0]?.line.warehouseId || po?.warehouseId || "";
                const firstLoc = grp.entries[0]?.line.locationId || "";
                const grpBins = (locationsQuery.data ?? []).filter((loc) => loc.warehouseId === firstWh);
                return (
                  <div key={grp.parentKey} className="overflow-hidden rounded-2xl border border-[#E6ECF5] bg-white">
                    <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[#EEF2F7] bg-[#F8FAFC] px-3.5 py-2.5">
                      <div className="flex min-w-0 items-center gap-3">
                        <ProductThumb src={grp.imageUrl} alt={grp.productName} size={42} />
                        <div className="min-w-0">
                          <p className="truncate text-[13px] font-bold text-[#0F172A]">{grp.productName}</p>
                          <p className="font-mono text-[11.5px] font-bold text-[#007AFF]">SKU Induk {grp.parentKey}</p>
                          <p className="text-[11px] text-[#64748B]">
                            {grp.entries.length} variasi · Diterima baik{" "}
                            <strong className="text-[#059669]">+{formatNumber(grpAccepted)} unit</strong>
                          </p>
                        </div>
                      </div>
                      {binMode === "PER_LINE" && (
                        <div className="flex flex-wrap items-center gap-1.5">
                          <select
                            value={firstWh}
                            onChange={(e) =>
                              applyGroupLocation(
                                grp.entries.map((e2) => e2.idx),
                                e.target.value,
                                "",
                              )
                            }
                            aria-label={`Gudang untuk semua variasi ${grp.parentKey}`}
                            className="h-8 rounded-lg border border-[#CBD5E1] bg-white px-2 text-[11.5px] font-medium text-[#0F172A]"
                          >
                            {warehouses.map((w) => (
                              <option key={w.id} value={w.id}>
                                {w.code} — {w.name}
                              </option>
                            ))}
                          </select>
                          <select
                            value={firstLoc}
                            disabled={grpBins.length === 0}
                            onChange={(e) =>
                              applyGroupLocation(
                                grp.entries.map((e2) => e2.idx),
                                firstWh,
                                e.target.value,
                              )
                            }
                            aria-label={`Bin untuk semua variasi ${grp.parentKey}`}
                            className="h-8 rounded-lg border border-[#CBD5E1] bg-white px-2 text-[11.5px] font-medium text-[#0F172A] disabled:opacity-50"
                          >
                            <option value="">
                              {grpBins.length === 0 ? "Tanpa bin" : "Set Bin semua variasi..."}
                            </option>
                            {grpBins.map((loc) => (
                              <option key={loc.id} value={loc.id}>
                                {loc.locationCode}
                                {loc.zone ? ` (${loc.zone})` : ""}
                              </option>
                            ))}
                          </select>
                        </div>
                      )}
                    </div>

                    <div className="space-y-1.5 p-2.5">
                      <div
                        className={cn(
                          "hidden items-center gap-2 px-2 text-[10.5px] font-bold tracking-wide text-[#64748B] uppercase sm:grid",
                          binMode === "PER_LINE" ? "grid-cols-12" : "grid-cols-12",
                        )}
                      >
                        <span className={binMode === "PER_LINE" ? "col-span-4" : "col-span-6"}>Variasi / SKU</span>
                        <span className="col-span-1 text-right">Datang</span>
                        <span className="col-span-1 text-right">Rusak</span>
                        <span className="col-span-1 text-right">Tolak</span>
                        {binMode === "PER_LINE" && (
                          <>
                            <span className="col-span-2">Gudang</span>
                            <span className="col-span-2">Lokasi Bin *</span>
                          </>
                        )}
                        <span className={cn("text-right", binMode === "PER_LINE" ? "col-span-1" : "col-span-3")}>
                          Baik
                        </span>
                      </div>

                      {grp.entries.map(({ line: l, idx }) => {
                        const accepted = Math.max(0, l.currentReceived - l.damagedQty - l.rejectedQty);
                        const problem = problems[idx];
                        const lineLocations = (locationsQuery.data ?? []).filter(
                          (loc) => loc.warehouseId === (l.warehouseId || po?.warehouseId),
                        );
                        return (
                          <div
                            key={l.poItemId}
                            className={cn(
                              "grid grid-cols-12 items-center gap-2 rounded-lg border px-2.5 py-2 text-[12px]",
                              problem ? "border-[#FECACA] bg-[#FEF2F2]/40" : "border-[#EEF2F7] bg-[#FAFBFD]",
                            )}
                          >
                            <div
                              className={cn(
                                "col-span-12 flex min-w-0 items-center gap-2",
                                binMode === "PER_LINE" ? "sm:col-span-4" : "sm:col-span-6",
                              )}
                            >
                              <ProductThumb
                                src={l.imageUrl || productById.get(l.variantId)?.imageUrl || grp.imageUrl}
                                alt={l.variantName || l.productName}
                                size={32}
                              />
                              <div className="min-w-0 flex-1">
                                <div className="flex flex-wrap items-center gap-1.5">
                                  <span className="font-mono text-[11.5px] font-bold text-[#007AFF]">{l.sku}</span>
                                  <span className="truncate font-medium text-[#0F172A]">
                                    {l.variantName || l.productName}
                                  </span>
                                </div>
                                <p className="text-[10.5px] text-[#64748B]">
                                  Order {formatNumber(l.orderedQty)} · Diterima {formatNumber(l.previouslyAccepted)} ·{" "}
                                  <span className="font-semibold text-[#B45309]">Sisa {formatNumber(l.outstanding)}</span>
                                </p>
                              </div>
                            </div>

                            <div className="col-span-4 sm:col-span-1">
                              <span className="mb-0.5 block text-[10px] font-semibold text-[#64748B] sm:hidden">Datang</span>
                              <input
                                type="number"
                                min={0}
                                value={l.currentReceived}
                                onChange={(e) =>
                                  updateLine(idx, { currentReceived: Math.max(0, Math.floor(Number(e.target.value))) })
                                }
                                aria-label={`Datang ${l.sku}`}
                                className={cn(inputCls, "h-8 px-2 text-right text-[12px] font-bold")}
                              />
                            </div>

                            <div className="col-span-4 sm:col-span-1">
                              <span className="mb-0.5 block text-[10px] font-semibold text-[#64748B] sm:hidden">Rusak</span>
                              <input
                                type="number"
                                min={0}
                                value={l.damagedQty}
                                onChange={(e) =>
                                  updateLine(idx, { damagedQty: Math.max(0, Math.floor(Number(e.target.value))) })
                                }
                                aria-label={`Rusak ${l.sku}`}
                                className={cn(inputCls, "h-8 px-2 text-right text-[12px] text-[#B45309]")}
                              />
                            </div>

                            <div className="col-span-4 sm:col-span-1">
                              <span className="mb-0.5 block text-[10px] font-semibold text-[#64748B] sm:hidden">Tolak</span>
                              <input
                                type="number"
                                min={0}
                                value={l.rejectedQty}
                                onChange={(e) =>
                                  updateLine(idx, { rejectedQty: Math.max(0, Math.floor(Number(e.target.value))) })
                                }
                                aria-label={`Ditolak ${l.sku}`}
                                className={cn(inputCls, "h-8 px-2 text-right text-[12px] text-[#DC2626]")}
                              />
                            </div>

                            {binMode === "PER_LINE" && (
                              <>
                                <div className="col-span-6 sm:col-span-2">
                                  <span className="mb-0.5 block text-[10px] font-semibold text-[#64748B] sm:hidden">
                                    Gudang
                                  </span>
                                  <select
                                    value={l.warehouseId || po?.warehouseId || ""}
                                    onChange={(e) => updateLine(idx, { warehouseId: e.target.value, locationId: "" })}
                                    aria-label={`Gudang ${l.sku}`}
                                    className={cn(inputCls, "h-8 px-2 text-[11.5px]")}
                                  >
                                    {warehouses.length === 0 && po?.warehouseId && (
                                      <option value={po.warehouseId}>{po.warehouseCode || "Gudang PO"}</option>
                                    )}
                                    {warehouses.map((w) => (
                                      <option key={w.id} value={w.id}>
                                        {w.code} — {w.name}
                                      </option>
                                    ))}
                                  </select>
                                </div>
                                <div className="col-span-6 sm:col-span-2">
                                  <span className="mb-0.5 block text-[10px] font-semibold text-[#64748B] sm:hidden">
                                    Lokasi Bin
                                  </span>
                                  <select
                                    value={l.locationId}
                                    onChange={(e) => updateLine(idx, { locationId: e.target.value })}
                                    disabled={lineLocations.length === 0}
                                    aria-label={`Lokasi Bin ${l.sku}`}
                                    className={cn(
                                      inputCls,
                                      "h-8 px-2 text-[11.5px]",
                                      lineLocations.length > 0 && l.currentReceived > 0 && !l.locationId && "border-[#F59E0B]",
                                    )}
                                  >
                                    <option value="">
                                      {lineLocations.length === 0 ? "— Tanpa bin —" : "Pilih bin..."}
                                    </option>
                                    {lineLocations.map((loc) => (
                                      <option key={loc.id} value={loc.id}>
                                        {loc.locationCode}
                                        {loc.zone ? ` (${loc.zone})` : ""}
                                      </option>
                                    ))}
                                  </select>
                                </div>
                              </>
                            )}

                            <div
                              className={cn(
                                "col-span-12 text-right font-extrabold text-[#059669]",
                                binMode === "PER_LINE" ? "sm:col-span-1" : "sm:col-span-3",
                              )}
                            >
                              +{formatNumber(accepted)}
                            </div>

                            {problem && (
                              <p className="col-span-12 text-[11.5px] font-semibold text-[#B91C1C]">{problem}</p>
                            )}
                          </div>
                        );
                      })}
                    </div>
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
