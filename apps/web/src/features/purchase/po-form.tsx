"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Layers, Paperclip, Plus, Save, Send, Sparkles, Trash2 } from "lucide-react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import { EnterprisePageHeader, EnterpriseStatusBadge } from "@/components/enterprise/enterprise-ui";
import type { ProcureReplenishmentItem, ProcureReplenishmentRequest } from "@/features/demand/types";
import {
  PO_EDITABLE,
  usePurchaseMutations,
  usePurchaseOrder,
  usePurchaseOrders,
  useSuppliers,
  type PurchaseOrderInput,
  paymentTermShort,
} from "@/features/purchase/api";
import {
  BackLink,
  ErrorBanner,
  Field,
  FormSection,
  inputCls,
  LoadingCard,
  primaryBtn,
  ProductThumb,
  secondaryBtn,
  SkuPicker,
  textareaCls,
  todayISO,
} from "@/features/purchase/ui";
import { useWarehouses } from "@/features/stock/queries";
import { api, errorMessage } from "@/lib/api/client";
import { useLocale } from "@/lib/i18n";
import { useCan } from "@/lib/auth/session";
import { formatIDR, type MasterSkuRecord } from "@/lib/enterprise/mock-data";
import { usePurchaseStore } from "@/lib/enterprise/purchase-store";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { ParentSkuAdder } from "@/features/purchase/parent-sku-adder";
import { approvalRequired, useApprovalPolicy } from "@/features/settings/approval-api";
import { cn, formatNumber } from "@/lib/utils/format";

type DraftLine = {
  key: string;
  product: MasterSkuRecord | null;
  orderedQty: number;
  unitCost: number;
};

let lineSeq = 0;
const newLine = (): DraftLine => ({ key: `l${++lineSeq}`, product: null, orderedQty: 1, unitCost: 0 });

/** Same arithmetic as the API (purchasing.Totals): PPN after discount, shipping after PPN. */
function computeTotals(lines: DraftLine[], discount: number, taxPct: number, shipping: number) {
  const subtotal = lines.reduce((s, l) => s + (l.product ? l.orderedQty * l.unitCost : 0), 0);
  const taxable = Math.max(0, subtotal - discount);
  const taxAmount = Math.round((taxable * taxPct) / 100);
  return { subtotal, taxable, taxAmount, total: taxable + taxAmount + shipping };
}

/** Create (no poId) or edit a purchase order on its own page. */
export function PurchaseOrderFormView({ poId }: { poId?: string }) {
  const { t } = useLocale();
  const router = useRouter();
  const searchParams = useSearchParams();
  const queryClient = useQueryClient();
  const canWrite = useCan("inventory:write");
  const editing = Boolean(poId);
  const fromDemand = !editing && searchParams.get("from") === "demand";
  const requestedIdsParam = searchParams.get("requests") ?? "";
  const poQuery = usePurchaseOrder(poId);
  const suppliersQuery = useSuppliers();
  const ordersQuery = usePurchaseOrders();
  const warehousesQuery = useWarehouses();
  const { centralInventory } = usePurchaseStore();
  const { visibleStores, activeStore, canViewAllStores, selectedStoreScope } = useSellerStores();
  const { savePurchaseOrder } = usePurchaseMutations();
  const demandStoreQueryParam =
    selectedStoreScope !== "ALL" && selectedStoreScope !== "NONE"
      ? activeStore?.id || selectedStoreScope
      : undefined;
  const demandReplQuery = useQuery({
    queryKey: ["procure-demand-replenishments", "PENDING_PROCURE_REVIEW", selectedStoreScope],
    queryFn: () =>
      api<{
        requests: ProcureReplenishmentRequest[];
        replenishments: ProcureReplenishmentItem[];
      }>("/demand/replenishments", {
        query: { status: "PENDING_PROCURE_REVIEW", store_id: demandStoreQueryParam },
      }),
    enabled: !editing && selectedStoreScope !== "NONE",
    // Opened from the Demand Engine: always re-read the queue. The cached list (staleTime 15s) can
    // predate the request just sent, and prefilling from it leaves the form empty.
    refetchOnMount: fromDemand ? "always" : true,
  });

  const [storeId, setStoreId] = useState<string>("ALL");
  const [storeInitDone, setStoreInitDone] = useState(false);
  const [demandPrefillDone, setDemandPrefillDone] = useState(false);
  // Requested replenishment requests that are no longer pending (already a PO, rejected, other store).
  const [demandPrefillMissing, setDemandPrefillMissing] = useState(0);
  const [selectedDemandReqIds, setSelectedDemandReqIds] = useState<string[]>([]);
  const [demandRecIds, setDemandRecIds] = useState<string[]>([]);
  const [supplierId, setSupplierId] = useState("");
  const [warehouseId, setWarehouseId] = useState("");
  const [orderDate, setOrderDate] = useState(todayISO());
  const [expectedDate, setExpectedDate] = useState(todayISO());
  const [discount, setDiscount] = useState(0);
  const [taxPct, setTaxPct] = useState(11);
  const [shippingCost, setShippingCost] = useState(0);
  const [orderReference, setOrderReference] = useState("");
  const [attachmentName, setAttachmentName] = useState("");
  const [notes, setNotes] = useState("");
  const [lines, setLines] = useState<DraftLine[]>(() => [newLine()]);
  const [loaded, setLoaded] = useState(!editing);
  const [saving, setSaving] = useState<"draft" | "submit" | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [adderOpen, setAdderOpen] = useState(false);
  const [bulkQty, setBulkQty] = useState("");
  const [bulkPrice, setBulkPrice] = useState("");
  const [parentPriceInputs, setParentPriceInputs] = useState<Record<string, string>>({});

  const suppliers = useMemo(() => suppliersQuery.data ?? [], [suppliersQuery.data]);
  const warehouses = useMemo(() => warehousesQuery.data ?? [], [warehousesQuery.data]);
  const productById = useMemo(() => new Map(centralInventory.map((p) => [p.id, p])), [centralInventory]);
  // Deleted (archived) SKUs cannot be ordered.
  const purchasable = useMemo(() => centralInventory.filter((p) => p.status !== "INACTIVE"), [centralInventory]);
  // Harga Satuan (harga beli) is the price paid to the supplier, taken from the latest PO line of each SKU.
  // HPP (product.costPrice) is the landed cost after receiving and is never used as a purchase price.
  const { lastPurchasePriceByVariant, lastPurchasePriceByParent } = useMemo(() => {
    const byVariant = new Map<string, number>();
    const byParent = new Map<string, number>();
    const orders = (ordersQuery.data ?? [])
      .filter((o) => o.status !== "DRAFT" && o.status !== "CANCELLED" && o.id !== poId)
      .sort((a, b) => (b.orderDate || b.createdAt).localeCompare(a.orderDate || a.createdAt));
    for (const po of orders) {
      for (const it of po.items ?? []) {
        if (it.unitCost <= 0) continue;
        if (!byVariant.has(it.variantId)) byVariant.set(it.variantId, it.unitCost);
        const prod = productById.get(it.variantId);
        const pKey = prod?.parentSku || prod?.sku;
        if (pKey && !byParent.has(pKey)) byParent.set(pKey, it.unitCost);
      }
    }
    return { lastPurchasePriceByVariant: byVariant, lastPurchasePriceByParent: byParent };
  }, [ordersQuery.data, poId, productById]);

  const purchasePriceOf = (variantId: string) => {
    const direct = lastPurchasePriceByVariant.get(variantId);
    if (direct && direct > 0) return direct;
    const prod = productById.get(variantId);
    const pKey = prod?.parentSku || prod?.sku;
    return pKey ? (lastPurchasePriceByParent.get(pKey) ?? 0) : 0;
  };

  // Backfill unitCost from historical POs if ordersQuery finishes loading after demand prefill.
  useEffect(() => {
    if (editing || lastPurchasePriceByVariant.size === 0) return;
    setLines((prev) => {
      let changed = false;
      const next = prev.map((l) => {
        if (!l.product || l.unitCost > 0) return l;
        const hist = purchasePriceOf(l.product.id);
        if (hist > 0) {
          changed = true;
          return { ...l, unitCost: hist };
        }
        return l;
      });
      return changed ? next : prev;
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [lastPurchasePriceByVariant, editing]);

  // Defaults for a new order: first active supplier, active/all store scope, and first warehouse.
  useEffect(() => {
    if (editing) return;
    if (!supplierId) {
      const first = suppliers.find((s) => s.status === "ACTIVE");
      if (first) setSupplierId(first.id);
    }
    if (!warehouseId && warehouses[0]) setWarehouseId(warehouses[0].id);
    if (!storeInitDone && (canViewAllStores || visibleStores.length > 0)) {
      if (activeStore) {
        setStoreId(activeStore.id);
      } else if (canViewAllStores) {
        setStoreId("ALL");
      } else if (visibleStores[0]) {
        setStoreId(visibleStores[0].id);
      }
      setStoreInitDone(true);
    }
  }, [editing, supplierId, suppliers, warehouseId, warehouses, storeInitDone, activeStore, canViewAllStores, visibleStores]);

  // Load the order being edited once, after the product master is available.
  useEffect(() => {
    if (loaded || !poQuery.data || centralInventory.length === 0) return;
    const po = poQuery.data;
    setStoreId(po.storeId ? po.storeId : "ALL");
    setSupplierId(po.supplierId);
    setWarehouseId(po.warehouseId);
    setOrderDate(po.orderDate);
    setExpectedDate(po.expectedDeliveryDate);
    setDiscount(po.discountAmount);
    setTaxPct(po.taxPct);
    setShippingCost(po.shippingCost);
    setOrderReference(po.orderReference);
    setAttachmentName(po.attachmentName);
    setNotes(po.notes);
    setLines(
      po.items.map((it) => ({
        key: `l${++lineSeq}`,
        product:
          productById.get(it.variantId) ??
          ({
            id: it.variantId,
            sku: it.sku,
            productName: it.productName,
            variant: it.variantName || "Default",
            barcode: it.barcode,
            costPrice: 0,
            physicalStock: 0,
          } as MasterSkuRecord),
        orderedQty: it.orderedQty,
        unitCost: it.unitCost,
      })),
    );
    setLoaded(true);
  }, [loaded, poQuery.data, centralInventory.length, productById]);

  const pendingDemandRequests = useMemo(
    () => demandReplQuery.data?.requests ?? [],
    [demandReplQuery.data?.requests],
  );

  function applyDemandRequestsSelection(nextReqIds: string[]) {
    setSelectedDemandReqIds(nextReqIds);
    const chosenSet = new Set(nextReqIds);
    const chosenReqs = pendingDemandRequests.filter((r) => chosenSet.has(r.request_id));
    if (chosenReqs.length === 0) {
      setDemandRecIds([]);
      setLines([newLine()]);
      return;
    }

    const recs = chosenReqs.flatMap((r) => r.items);
    const firstWithSup = recs.find((r) => r.supplier_id);
    if (firstWithSup?.supplier_id && suppliers.some((s) => s.id === firstWithSup.supplier_id)) {
      setSupplierId(firstWithSup.supplier_id);
    }
    const firstWithWh = recs.find((r) => r.warehouse_id);
    if (firstWithWh?.warehouse_id && warehouses.some((w) => w.id === firstWithWh.warehouse_id)) {
      setWarehouseId(firstWithWh.warehouse_id);
    }
    const firstWithStore = recs.find((r) => r.store_id);
    if (firstWithStore?.store_id) {
      setStoreId(firstWithStore.store_id);
      setStoreInitDone(true);
    }

    const maxLead = Math.max(1, ...recs.map((r) => r.supplier_lead_time_days || 14));
    const eta = new Date();
    eta.setDate(eta.getDate() + maxLead);
    setExpectedDate(eta.toISOString().slice(0, 10));

    // Merge items by variant_id so selecting multiple requests never produces duplicate PO lines
    const mergedByVariant = new Map<string, { item: ProcureReplenishmentItem; totalQty: number }>();
    for (const r of recs) {
      const cur = mergedByVariant.get(r.variant_id);
      if (cur) {
        cur.totalQty += Math.max(1, r.recommended_qty);
        if (r.estimated_unit_cost > 0) {
          cur.item = r;
        }
      } else {
        mergedByVariant.set(r.variant_id, { item: r, totalQty: Math.max(1, r.recommended_qty) });
      }
    }

    const draftLines: DraftLine[] = Array.from(mergedByVariant.values()).map(({ item: r, totalQty }) => {
      const existing = productById.get(r.variant_id);
      const unitCost = r.estimated_unit_cost > 0 ? r.estimated_unit_cost : purchasePriceOf(r.variant_id);
      const product: MasterSkuRecord =
        existing ??
        ({
          id: r.variant_id,
          sku: r.sku,
          parentSku: r.parent_sku || r.sku,
          productName: r.product_name,
          variant: r.variant_name || "Default",
          imageUrl: r.image_url || "",
          parentImageUrl: r.image_url || "",
          costPrice: 0,
          physicalStock: r.available_stock,
          availableStock: r.available_stock,
          incomingStock: r.incoming_stock,
          safetyStock: r.safety_stock,
          reorderPoint: r.reorder_point,
          barcode: "",
          status: "HEALTHY",
        } as unknown as MasterSkuRecord);
      return {
        key: `l${++lineSeq}`,
        product,
        orderedQty: totalQty,
        unitCost,
      };
    });

    const codes = chosenReqs.map((r) => r.request_code).join(", ");
    setNotes(
      `Dibuat dari Rekomendasi Replenishment PROViO Inventory · Demand Engine (${codes} · ${draftLines.length} SKU, Lead Time ${maxLead} hari).`,
    );
    setLines(draftLines);
    setDemandRecIds(recs.map((r) => r.id));
  }

  // Auto-prefill selected request(s) when opened from Demand Engine / Purchase Orders (?from=demand&requests=...).
  // It waits for a fresh fetch: the cached list can predate a request just sent from the Demand Engine,
  // and a prefill from it would leave the form empty for good. It also waits for suppliers and
  // warehouses, so the request's supplier is used instead of the default first one.
  const demandDataReady =
    demandReplQuery.isSuccess &&
    demandReplQuery.isFetchedAfterMount &&
    !demandReplQuery.isFetching &&
    !suppliersQuery.isLoading &&
    !warehousesQuery.isLoading;
  useEffect(() => {
    if (!fromDemand || demandPrefillDone || !demandDataReady) return;
    const paramIds = requestedIdsParam
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    if (pendingDemandRequests.length === 0) {
      if (paramIds.length > 0) setDemandPrefillMissing(paramIds.length);
      setDemandPrefillDone(true);
      return;
    }
    const validIds =
      paramIds.length > 0
        ? pendingDemandRequests.filter((r) => paramIds.includes(r.request_id)).map((r) => r.request_id)
        : pendingDemandRequests.map((r) => r.request_id);
    setDemandPrefillMissing(paramIds.length > 0 ? paramIds.length - validIds.length : 0);

    applyDemandRequestsSelection(validIds);
    setDemandPrefillDone(true);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [fromDemand, demandPrefillDone, demandDataReady, pendingDemandRequests, requestedIdsParam, productById, suppliers, warehouses]);

  const poPolicy = useApprovalPolicy("PURCHASE_ORDER");
  const totals = useMemo(
    () => computeTotals(lines, discount, taxPct, shippingCost),
    [lines, discount, taxPct, shippingCost],
  );
  const chosenIds = useMemo(
    () => new Set(lines.map((l) => l.product?.id).filter((x): x is string => Boolean(x))),
    [lines],
  );
  const totalUnits = lines.reduce((s, l) => s + (l.product ? l.orderedQty : 0), 0);

  function updateLine(key: string, patch: Partial<DraftLine>) {
    setLines((prev) => prev.map((l) => (l.key === key ? { ...l, ...patch } : l)));
  }

  /** Adds the variants picked from a parent SKU; empty rows are dropped. */
  function addVariants(items: { product: MasterSkuRecord; qty: number }[]) {
    setLines((prev) => [
      ...prev.filter((l) => l.product),
      ...items.map((it) => ({
        key: `l${++lineSeq}`,
        product: it.product,
        orderedQty: it.qty,
        unitCost: purchasePriceOf(it.product.id),
      })),
    ]);
  }

  /** Applies one Jumlah and/or Harga Satuan to every product line; an empty field leaves that value unchanged. */
  function applyBulkToAllLines() {
    const qty = bulkQty.trim() === "" ? null : Math.max(1, Math.floor(Number(bulkQty)));
    const price = bulkPrice.trim() === "" ? null : Math.max(0, Number(bulkPrice));
    if (qty === null && price === null) return;
    setLines((prev) =>
      prev.map((l) =>
        l.product
          ? {
            ...l,
            ...(qty !== null ? { orderedQty: qty } : {}),
            ...(price !== null ? { unitCost: price } : {}),
          }
          : l,
      ),
    );
  }

  /** Sets every product line's Harga Satuan to that SKU's last purchase price (lines without one keep their price). */
  function applyLastPurchaseToAllLines() {
    setLines((prev) =>
      prev.map((l) => {
        const price = l.product ? purchasePriceOf(l.product.id) : 0;
        return price > 0 ? { ...l, unitCost: price } : l;
      }),
    );
  }

  function applyPriceToParentGroup(groupKeys: Set<string>, price: number) {
    const clean = Math.max(0, price);
    setLines((prev) => prev.map((l) => (groupKeys.has(l.key) && l.product ? { ...l, unitCost: clean } : l)));
  }

  function applyHistoryToParentGroup(groupKeys: Set<string>) {
    setLines((prev) =>
      prev.map((l) => {
        if (!groupKeys.has(l.key) || !l.product) return l;
        const price = purchasePriceOf(l.product.id);
        return price > 0 ? { ...l, unitCost: price } : l;
      }),
    );
  }

  const hasLastPurchaseLines = lines.some((l) => l.product && purchasePriceOf(l.product.id) > 0);

  function removeLines(keys: Set<string>) {
    setLines((prev) => {
      const next = prev.filter((l) => !keys.has(l.key));
      return next.length > 0 ? next : [newLine()];
    });
  }

  // Lines grouped by parent SKU (first appearance order); new rows last.
  const groups = useMemo(() => {
    const map = new Map<string, DraftLine[]>();
    for (const l of lines) {
      const key = l.product ? l.product.parentSku || l.product.sku : "";
      map.set(key, [...(map.get(key) ?? []), l]);
    }
    const out = Array.from(map.entries()).filter(([k]) => k !== "");
    if (map.has("")) out.push(["", map.get("")!]);
    return out;
  }, [lines]);

  async function save(submit: boolean) {
    setError(null);
    if (!supplierId) {
      setError("Pilih supplier terlebih dahulu.");
      return;
    }
    if (!warehouseId) {
      setError("Pilih gudang tujuan terlebih dahulu.");
      return;
    }
    const valid = lines.filter((l) => l.product);
    if (valid.length === 0) {
      setError("Tambahkan minimal 1 produk.");
      return;
    }
    if (valid.some((l) => l.orderedQty <= 0)) {
      setError("Jumlah setiap produk harus lebih dari 0.");
      return;
    }
    const input: PurchaseOrderInput = {
      storeId: storeId === "ALL" ? "" : storeId,
      supplierId,
      warehouseId,
      orderDate,
      expectedDeliveryDate: expectedDate,
      discountAmount: discount,
      taxPct,
      shippingCost,
      orderReference,
      attachmentName,
      notes,
      submit,
      items: valid.map((l) => ({ variantId: l.product!.id, orderedQty: l.orderedQty, unitCost: l.unitCost })),
    };
    setSaving(submit ? "submit" : "draft");
    try {
      const saved = await savePurchaseOrder(poId, input);
      queryClient.invalidateQueries({ queryKey: ["inventory-balances"] });
      queryClient.invalidateQueries({ queryKey: ["PROVIO-demand-report"] });
      if (!editing && (selectedDemandReqIds.length > 0 || demandRecIds.length > 0)) {
        try {
          await api("/demand/replenishments/convert", {
            method: "POST",
            body: {
              request_ids: selectedDemandReqIds,
              recommendation_ids: demandRecIds,
              po_number: saved.poNumber,
            },
          });
          queryClient.invalidateQueries({ queryKey: ["procure-demand-replenishments"] });
          queryClient.invalidateQueries({ queryKey: ["PROVIO-demand-report"] });
        } catch {
          // Non-blocking status sync; the PO itself is already safely saved.
        }
      }
      const isPreservedApprovedOrOrdered =
        editing && (poQuery.data?.status === "APPROVED" || poQuery.data?.status === "ORDERED");
      const msg = isPreservedApprovedOrOrdered
        ? `Perubahan ${saved.poNumber} berhasil disimpan (status tetap ${saved.status === "ORDERED" ? "ORDERED / Incoming" : "APPROVED"}).`
        : submit
          ? `${saved.poNumber} diajukan untuk approval. Approval harus dilakukan user lain (dual control).`
          : `${saved.poNumber} disimpan sebagai draft.`;
      router.push(`/purchase/orders/${saved.id}?notice=${encodeURIComponent(msg)}`);
    } catch (err) {
      setError(errorMessage(err));
      setSaving(null);
    }
  }

  if (editing && (poQuery.isLoading || (!loaded && centralInventory.length === 0))) {
    return <LoadingCard text="Memuat Purchase Order..." />;
  }
  if (editing && poQuery.isError) {
    return (
      <div className="space-y-4">
        <BackLink href="/purchase/orders" label="Kembali ke Purchase Orders" />
        <ErrorBanner message={errorMessage(poQuery.error)} />
      </div>
    );
  }
  const po = poQuery.data;
  if (editing && po && !PO_EDITABLE.includes(po.status)) {
    return (
      <div className="space-y-4">
        <BackLink href={`/purchase/orders/${po.id}`} label={`Kembali ke ${po.poNumber}`} />
        <ErrorBanner
          message={`${po.poNumber} berstatus ${po.status} dan tidak bisa diedit lagi. PO hanya bisa diedit sebelum penerimaan barang (DRAFT, PENDING APPROVAL, APPROVED, atau ORDERED).`}
        />
      </div>
    );
  }

  const activeSuppliers = suppliers.filter((s) => s.status === "ACTIVE" || s.id === supplierId);
  const selectedSupplier = suppliers.find((s) => s.id === supplierId);

  return (
    <div className="space-y-5">
      <BackLink
        href={editing && po ? `/purchase/orders/${po.id}` : "/purchase/orders"}
        label={editing && po ? `Kembali ke ${po.poNumber}` : "Kembali ke Purchase Orders"}
      />
      <EnterprisePageHeader
        category="PURCHASE MANAGEMENT · PURCHASE ORDER"
        title={editing && po ? `Edit ${po.poNumber}` : "Buat Purchase Order"}
        description="Nomor PO dibuat otomatis saat disimpan. PO belum menambah stok fisik: stok bertambah hanya saat barang diterima (Goods Receiving)."
        actions={editing && po ? <EnterpriseStatusBadge status={po.status} /> : undefined}
      />

      <ErrorBanner message={error} />
      {editing && po && (po.status === "APPROVED" || po.status === "ORDERED") && (
        <div className="rounded-xl border border-[#BFDBFE] bg-[#EFF6FF] px-4 py-2.5 text-[12.5px] font-medium text-[#1E3A8A]">
          {po.status === "ORDERED" ? (
            <>
              PO ini sedang berstatus <strong>ORDERED (Incoming)</strong>. Perubahan daftar SKU, kuantitas, biaya, atau gudang akan langsung memperbarui perhitungan <strong>Incoming Stock</strong> dengan tetap mempertahankan status <strong>ORDERED</strong>.
            </>
          ) : (
            <>
              PO ini berstatus <strong>APPROVED</strong>. Perubahan yang disimpan akan langsung diterapkan dengan tetap mempertahankan status <strong>APPROVED</strong>.
            </>
          )}
        </div>
      )}
      {fromDemand && !demandPrefillDone && !demandReplQuery.isError && (
        <LoadingCard text={t("Mengisi SKU otomatis dari Rekomendasi Replenishment Demand Engine...", "Filling in SKUs from the Demand Engine replenishment recommendations...")} />
      )}
      {fromDemand && demandReplQuery.isError && (
        <div role="alert" className="rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-[12.5px] font-semibold text-rose-700">
          {t("Gagal memuat Rekomendasi Replenishment", "Could not load the replenishment recommendations")}: {errorMessage(demandReplQuery.error)}
        </div>
      )}
      {fromDemand && demandPrefillDone && demandPrefillMissing > 0 && (
        <div role="status" className="rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-[12.5px] font-semibold text-amber-800">
          {t(
            "{n} request rekomendasi tidak ditemukan di antrean “Menunggu Review Procure” untuk Store yang dipilih (mungkin sudah menjadi PO, ditolak, atau milik Store lain). Ganti Store di atas atau pilih rekomendasi lain di bawah.",
            "{n} recommendation requests are not in the “Pending Procure Review” queue for the selected store (already a PO, rejected, or another store's). Change the store above or pick another recommendation below.",
            { n: demandPrefillMissing },
          )}
        </div>
      )}
      {!editing && pendingDemandRequests.length > 0 && (
        <div className="rounded-2xl border border-[#B3D7FF] bg-[#F8FAFF] p-4">
          <div className="mb-2.5 flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2 text-[13px] font-bold text-[#003D80]">
              <Sparkles className="h-4 w-4 shrink-0 text-[#007AFF]" />
              <span>
                Pilih Satu atau Beberapa Rekomendasi Replenishment Demand Engine ({selectedDemandReqIds.length}/
                {pendingDemandRequests.length} dipilih)
              </span>
            </div>
            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={() => applyDemandRequestsSelection(pendingDemandRequests.map((r) => r.request_id))}
                className="text-[11.5px] font-semibold text-[#007AFF] hover:underline"
              >
                Pilih Semua
              </button>
              {selectedDemandReqIds.length > 0 && (
                <button
                  type="button"
                  onClick={() => applyDemandRequestsSelection([])}
                  className="text-[11.5px] font-semibold text-[#64748B] hover:underline"
                >
                  Kosongkan
                </button>
              )}
            </div>
          </div>
          <div className="flex flex-wrap gap-2">
            {pendingDemandRequests.map((r) => {
              const active = selectedDemandReqIds.includes(r.request_id);
              return (
                <label
                  key={r.request_id}
                  className={cn(
                    "inline-flex cursor-pointer items-center gap-2 rounded-xl border px-3 py-2 text-[12px] transition",
                    active
                      ? "border-[#007AFF] bg-white text-[#0F172A] shadow-2xs"
                      : "border-[#DCE3EE] bg-white/70 text-[#475569] hover:bg-white",
                  )}
                >
                  <input
                    type="checkbox"
                    checked={active}
                    onChange={() => {
                      const next = active
                        ? selectedDemandReqIds.filter((id) => id !== r.request_id)
                        : [...selectedDemandReqIds, r.request_id];
                      applyDemandRequestsSelection(next);
                    }}
                    className="h-4 w-4 rounded border-[#CBD5E1] text-[#007AFF] focus:ring-[#007AFF]"
                  />
                  <span className="font-mono font-bold text-[#007AFF]">{r.request_code}</span>
                  <span className="max-w-[200px] truncate font-medium">{r.primary_product_name}</span>
                  <span className="rounded-md bg-[#EFF6FF] px-1.5 py-0.5 text-[11px] font-bold text-[#007AFF]">
                    {formatNumber(r.sku_count)} SKU · +{formatNumber(r.total_recommended_qty)} unit
                  </span>
                </label>
              );
            })}
          </div>
        </div>
      )}
      {!canWrite && <ErrorBanner message="Anda tidak memiliki izin membuat atau mengubah PO (inventory:write)." />}
      {suppliersQuery.isSuccess && suppliers.filter((s) => s.status === "ACTIVE").length === 0 && (
        <div className="rounded-xl border border-[#FDE68A] bg-[#FFFBEB] px-4 py-2.5 text-[13px] text-[#92400E]">
          Belum ada supplier aktif.{" "}
          <Link href="/purchase/suppliers/new" className="font-bold underline">
            Tambah supplier
          </Link>{" "}
          terlebih dahulu.
        </div>
      )}

      <FormSection title="Supplier, Store & Pengiriman">
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-6">
          <Field label="Supplier" required className="lg:col-span-2">
            <select value={supplierId} onChange={(e) => setSupplierId(e.target.value)} className={inputCls}>
              <option value="" disabled>
                Pilih supplier
              </option>
              {activeSuppliers.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name} ({s.code}) · {paymentTermShort(s.paymentTerms)}
                  {s.status !== "ACTIVE" ? ` · ${s.status}` : ""}
                </option>
              ))}
            </select>
          </Field>
          <Field label="Peruntukan Store" className="lg:col-span-2">
            <select
              value={storeId}
              onChange={(e) => setStoreId(e.target.value)}
              aria-label="Peruntukan Store"
              className={inputCls}
            >
              {(canViewAllStores || (editing && !po?.storeId)) && (
                <option value="ALL">Semua Store (Tidak terkait store tertentu)</option>
              )}
              {editing &&
                po?.storeId &&
                !visibleStores.some((st) => st.id === po.storeId) && (
                  <option value={po.storeId}>
                    {po.storeCode} — {po.storeName}
                  </option>
                )}
              {visibleStores.map((st) => (
                <option key={st.id} value={st.id}>
                  {st.storeCode} — {st.storeName}
                </option>
              ))}
            </select>
          </Field>
          <Field label="Gudang Tujuan" required className="lg:col-span-2">
            <select value={warehouseId} onChange={(e) => setWarehouseId(e.target.value)} className={inputCls}>
              <option value="" disabled>
                {warehousesQuery.isLoading ? "Memuat gudang..." : "Pilih gudang"}
              </option>
              {warehouses.map((w) => (
                <option key={w.id} value={w.id}>
                  {w.code} — {w.name}
                </option>
              ))}
            </select>
          </Field>
          <Field label="Tanggal Order" required className="lg:col-span-2">
            <input type="date" value={orderDate} onChange={(e) => setOrderDate(e.target.value)} className={inputCls} />
          </Field>
          <Field label="Estimasi Kedatangan" required className="lg:col-span-2">
            <input
              type="date"
              value={expectedDate}
              min={orderDate}
              onChange={(e) => setExpectedDate(e.target.value)}
              className={inputCls}
            />
          </Field>
          <Field
            label="Referensi Order"
            hint="No. pesanan / invoice dari supplier, atau tautannya (mis. 1688, Alibaba)."
            className="lg:col-span-2"
          >
            <input
              type="text"
              value={orderReference}
              maxLength={200}
              onChange={(e) => setOrderReference(e.target.value)}
              placeholder="Opsional"
              aria-label="Referensi Order"
              className={inputCls}
            />
          </Field>
          {selectedSupplier && (
            <div className="rounded-xl bg-[#F8FAFC] px-3 py-2 text-[12px] text-[#475569] sm:col-span-2 lg:col-span-6">
              PIC <strong className="text-[#0F172A]">{selectedSupplier.contactPerson || "—"}</strong> ·{" "}
              {selectedSupplier.phone || "—"} · {selectedSupplier.email || "—"}
            </div>
          )}
        </div>
      </FormSection>

      <FormSection
        title={`Produk (${lines.filter((l) => l.product).length} SKU · ${formatNumber(totalUnits)} unit)`}
        description="Harga satuan adalah harga beli ke supplier (default: harga beli terakhir SKU). HPP hanya info dan tidak dipakai sebagai harga beli."
        actions={
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              onClick={applyLastPurchaseToAllLines}
              disabled={!canWrite || !hasLastPurchaseLines}
              title="Isi ulang Harga Satuan semua produk dengan harga beli terakhir masing-masing SKU"
              className="inline-flex h-8 items-center gap-1 rounded-lg bg-[#F1F5F9] px-3 text-[12px] font-semibold text-[#334155] hover:bg-[#E2E8F0] disabled:opacity-50"
            >
              <Sparkles className="h-3.5 w-3.5" />
              <span>Terapkan Harga Beli Terakhir</span>
            </button>
            <button
              type="button"
              onClick={() => setAdderOpen(true)}
              className="inline-flex h-8 items-center gap-1 rounded-lg bg-[#007AFF] px-3 text-[12px] font-semibold text-white hover:bg-[#0062CC]"
            >
              <Layers className="h-3.5 w-3.5" />
              <span>Tambah per SKU Induk</span>
            </button>
            <button
              type="button"
              onClick={() => setLines((prev) => [...prev, newLine()])}
              className="inline-flex h-8 items-center gap-1 rounded-lg bg-[#E6F2FF] px-3 text-[12px] font-semibold text-[#007AFF] hover:bg-[#CCE4FF]"
            >
              <Plus className="h-3.5 w-3.5" />
              <span>Tambah Produk</span>
            </button>
          </div>
        }
      >
        {lines.some((l) => l.product) && (
          <div className="mb-3 flex flex-wrap items-end gap-2 rounded-2xl border border-dashed border-[#CBD5E1] bg-[#F8FAFC] p-2.5">
            <label className="flex flex-col gap-1 text-[11px] font-semibold text-[#64748B]">
              Jumlah semua baris
              <input
                type="number"
                min={1}
                value={bulkQty}
                onChange={(e) => setBulkQty(e.target.value)}
                placeholder="Tidak diubah"
                aria-label="Jumlah untuk semua baris"
                className={cn(inputCls, "h-9 w-32 text-right")}
              />
            </label>
            <label className="flex flex-col gap-1 text-[11px] font-semibold text-[#64748B]">
              Harga satuan semua baris
              <input
                type="number"
                min={0}
                value={bulkPrice}
                onChange={(e) => setBulkPrice(e.target.value)}
                placeholder="Tidak diubah"
                aria-label="Harga satuan untuk semua baris"
                className={cn(inputCls, "h-9 w-40 text-right")}
              />
            </label>
            <button
              type="button"
              onClick={applyBulkToAllLines}
              disabled={!canWrite || (bulkQty.trim() === "" && bulkPrice.trim() === "")}
              className="inline-flex h-9 items-center gap-1 rounded-lg bg-[#007AFF] px-3 text-[12px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50"
            >
              Terapkan ke Semua
            </button>
          </div>
        )}
        <div className="hidden grid-cols-12 gap-2 px-1 pb-1.5 text-[11px] font-bold text-[#64748B] uppercase sm:grid">
          <span className="col-span-6">Produk / SKU</span>
          <span className="col-span-2 text-right">Jumlah</span>
          <span className="col-span-2 text-right">Harga Satuan</span>
          <span className="col-span-2 text-right">Total</span>
        </div>
        <div className="space-y-3">
          {groups.map(([parentKey, groupLines]) => {
            const head = groupLines[0]?.product;
            const groupUnits = groupLines.reduce((sum, l) => sum + (l.product ? l.orderedQty : 0), 0);
            const groupValue = groupLines.reduce((sum, l) => sum + (l.product ? l.orderedQty * l.unitCost : 0), 0);
            return (
              <div key={parentKey || "new"} className="rounded-2xl border border-[#E6ECF5] bg-white">
                {parentKey && head ? (
                  <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[#EEF2F7] px-3 py-2.5">
                    <div className="flex min-w-0 flex-1 items-center gap-3">
                      <ProductThumb src={head.parentImageUrl || head.imageUrl} alt={head.productName} size={48} />
                      <div className="min-w-0 flex-1">
                        <p className="truncate text-[13px] font-bold text-[#0F172A]">{head.productName}</p>
                        <p className="font-mono text-[11.5px] font-bold text-[#007AFF]">SKU Induk {parentKey}</p>
                        <p className="text-[11px] text-[#64748B]">
                          {groupLines.length} variasi · {formatNumber(groupUnits)} unit · {formatIDR(groupValue)}
                        </p>
                      </div>
                    </div>
                    <div className="flex flex-wrap items-center gap-1.5">
                      {(() => {
                        const groupKeySet = new Set(groupLines.map((l) => l.key));
                        const groupHasHist = groupLines.some((l) => l.product && purchasePriceOf(l.product.id) > 0);
                        const rawParentPrice = parentPriceInputs[parentKey] ?? "";
                        const parsedParentPrice = Number(rawParentPrice);
                        return (
                          <>
                            {groupHasHist && (
                              <button
                                type="button"
                                disabled={!canWrite}
                                onClick={() => applyHistoryToParentGroup(groupKeySet)}
                                title="Ambil harga beli historis terakhir untuk semua variasi SKU Induk ini"
                                className="inline-flex h-8 items-center gap-1 rounded-lg border border-[#DCE3EE] bg-[#F8FAFC] px-2.5 text-[11.5px] font-semibold text-[#334155] hover:bg-[#E2E8F0] disabled:opacity-50"
                              >
                                <Sparkles className="h-3 w-3 text-[#007AFF]" />
                                <span>Historis</span>
                              </button>
                            )}
                            <div className="inline-flex items-center overflow-hidden rounded-lg border border-[#CBD5E1] bg-white">
                              <input
                                type="number"
                                min={0}
                                value={rawParentPrice}
                                onChange={(e) =>
                                  setParentPriceInputs((prev) => ({ ...prev, [parentKey]: e.target.value }))
                                }
                                placeholder="Harga satuan..."
                                aria-label={`Harga satuan untuk SKU Induk ${parentKey}`}
                                className="h-8 w-28 px-2 text-right text-[12px] font-medium text-[#0F172A] focus:outline-none"
                              />
                              <button
                                type="button"
                                disabled={!canWrite || rawParentPrice.trim() === "" || Number.isNaN(parsedParentPrice)}
                                onClick={() => applyPriceToParentGroup(groupKeySet, parsedParentPrice)}
                                className="h-8 bg-[#007AFF] px-2.5 text-[11.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-40"
                              >
                                Apply All
                              </button>
                            </div>
                          </>
                        );
                      })()}
                      <button
                        type="button"
                        onClick={() => removeLines(new Set(groupLines.map((l) => l.key)))}
                        className="inline-flex h-8 items-center gap-1 rounded-lg px-2 text-[11.5px] font-semibold text-[#DC2626] hover:bg-[#FEE2E2]"
                        aria-label={`Hapus semua variasi ${parentKey}`}
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                        <span className="hidden sm:inline">Hapus</span>
                      </button>
                    </div>
                  </div>
                ) : (
                  <p className="border-b border-[#EEF2F7] px-3 py-2 text-[11.5px] font-semibold text-[#64748B]">
                    Pilih produk
                  </p>
                )}
                <div className="space-y-2 p-2.5">
                  {groupLines.map((line) => (
                    <div
                      key={line.key}
                      className="grid grid-cols-12 items-start gap-2 rounded-xl border border-[#EEF2F7] bg-[#FAFBFD] p-2.5"
                    >
                      <div className="col-span-12 flex items-start gap-2.5 sm:col-span-6">
                        <ProductThumb
                          src={line.product?.imageUrl}
                          alt={line.product?.variant || line.product?.productName || "Produk"}
                          size={40}
                        />
                        <div className="min-w-0 flex-1">
                          <SkuPicker
                            products={purchasable}
                            value={line.product}
                            excludeIds={chosenIds}
                            onSelect={(p) =>
                              updateLine(line.key, { product: p, unitCost: purchasePriceOf(p.id) || line.unitCost })
                            }
                          />
                        </div>
                      </div>
                      <input
                        type="number"
                        min={1}
                        value={line.orderedQty}
                        onChange={(e) => updateLine(line.key, { orderedQty: Math.max(0, Math.floor(Number(e.target.value))) })}
                        aria-label="Jumlah"
                        className={cn(inputCls, "col-span-4 text-right sm:col-span-2")}
                      />
                      <div className="col-span-4 sm:col-span-2">
                        <input
                          type="number"
                          min={0}
                          value={line.unitCost}
                          onChange={(e) => updateLine(line.key, { unitCost: Math.max(0, Number(e.target.value)) })}
                          aria-label="Harga satuan"
                          className={cn(inputCls, "w-full text-right")}
                        />
                        {line.product && (
                          <div className="mt-0.5 flex flex-col items-end gap-0.5 text-[10.5px]">
                            <span className="truncate text-[#64748B]">
                              HPP {line.product.costPrice > 0 ? formatIDR(line.product.costPrice) : "belum diisi"}
                            </span>
                            {(() => {
                              const hist = purchasePriceOf(line.product.id);
                              if (hist <= 0) return null;
                              return (
                                <button
                                  type="button"
                                  onClick={() => updateLine(line.key, { unitCost: hist })}
                                  className="font-semibold text-[#007AFF] hover:underline"
                                  title="Klik untuk isi Harga Satuan dari PO historis sebelumnya"
                                >
                                  Historis: {formatIDR(hist)}
                                </button>
                              );
                            })()}
                          </div>
                        )}
                      </div>
                      <div className="col-span-4 flex h-10 items-center justify-end gap-1.5 sm:col-span-2">
                        <span className="text-[12.5px] font-bold text-[#0F172A]">
                          {formatIDR(line.product ? line.orderedQty * line.unitCost : 0)}
                        </span>
                        <button
                          type="button"
                          disabled={lines.length <= 1}
                          onClick={() => removeLines(new Set([line.key]))}
                          className="flex h-8 w-8 items-center justify-center rounded-lg text-[#DC2626] hover:bg-[#FEE2E2] disabled:opacity-30"
                          aria-label="Hapus baris"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      </div>
                    </div>
                  ))}
                </div>
              </div>
            );
          })}
        </div>
        <ParentSkuAdder
          open={adderOpen}
          onClose={() => setAdderOpen(false)}
          products={purchasable}
          chosenIds={chosenIds}
          purchasePriceOf={purchasePriceOf}
          onAdd={addVariants}
        />
      </FormSection>

      <div className="grid gap-5 lg:grid-cols-3">
        <FormSection title="Biaya & Catatan" description="PPN dihitung dari subtotal setelah diskon.">
          <div className="grid gap-4 sm:grid-cols-3 lg:grid-cols-1">
            <Field label="Diskon (Rp)">
              <input
                type="number"
                min={0}
                value={discount}
                onChange={(e) => setDiscount(Math.max(0, Number(e.target.value)))}
                className={inputCls}
              />
            </Field>
            <Field label="PPN (%)">
              <input
                type="number"
                min={0}
                max={100}
                step="0.01"
                value={taxPct}
                onChange={(e) => setTaxPct(Math.min(100, Math.max(0, Number(e.target.value))))}
                className={inputCls}
              />
            </Field>
            <Field label="Ongkos Kirim (Rp)">
              <input
                type="number"
                min={0}
                value={shippingCost}
                onChange={(e) => setShippingCost(Math.max(0, Number(e.target.value)))}
                className={inputCls}
              />
            </Field>
          </div>
        </FormSection>

        <FormSection title="Lampiran & Catatan">
          <div className="space-y-4">
            <Field label="Lampiran (Quotation / Kontrak)" hint="Hanya nama berkas yang dicatat di PO.">
              <label className="flex cursor-pointer items-center gap-2 rounded-xl border border-dashed border-[#CBD5E1] bg-[#FAFBFD] px-3.5 py-2.5 text-[12.5px] text-[#475569] hover:border-[#007AFF]">
                <Paperclip className="h-4 w-4 shrink-0 text-[#007AFF]" />
                <span className="truncate">{attachmentName || "Pilih berkas PDF / gambar..."}</span>
                <input
                  type="file"
                  className="sr-only"
                  onChange={(e) => setAttachmentName(e.target.files?.[0]?.name ?? "")}
                />
              </label>
            </Field>
            <Field label="Catatan untuk Supplier">
              <textarea
                rows={4}
                value={notes}
                onChange={(e) => setNotes(e.target.value)}
                placeholder="Instruksi pengemasan, jadwal bongkar muat..."
                className={textareaCls}
              />
            </Field>
          </div>
        </FormSection>

        <FormSection title="Ringkasan">
          <div className="space-y-2 text-[13px]">
            <div className="flex justify-between">
              <span className="text-[#64748B]">Subtotal</span>
              <span className="font-semibold">{formatIDR(totals.subtotal)}</span>
            </div>
            <div className="flex justify-between">
              <span className="text-[#64748B]">Diskon</span>
              <span className="text-[#DC2626]">− {formatIDR(discount)}</span>
            </div>
            <div className="flex justify-between">
              <span className="text-[#64748B]">PPN ({taxPct}%)</span>
              <span>{formatIDR(totals.taxAmount)}</span>
            </div>
            <div className="flex justify-between">
              <span className="text-[#64748B]">Ongkos Kirim</span>
              <span>{formatIDR(shippingCost)}</span>
            </div>
            <div className="flex justify-between border-t border-[#CBD5E1] pt-2 text-[15px] font-extrabold text-[#0B132B]">
              <span>Total</span>
              <span>{formatIDR(totals.total)}</span>
            </div>
            {discount > totals.subtotal && (
              <p className="text-[11.5px] font-medium text-[#DC2626]">Diskon melebihi subtotal.</p>
            )}
          </div>
        </FormSection>
      </div>

      <ErrorBanner message={error} />

      <div className="flex flex-wrap justify-end gap-2.5">
        <button
          type="button"
          onClick={() => router.push(editing && po ? `/purchase/orders/${po.id}` : "/purchase/orders")}
          className={secondaryBtn}
        >
          Batal
        </button>
        {editing && po && (po.status === "APPROVED" || po.status === "ORDERED") ? (
          <button
            type="button"
            disabled={saving !== null || !canWrite}
            onClick={() => void save(true)}
            className={primaryBtn}
          >
            <Save className="h-4 w-4" />
            <span>
              {saving !== null
                ? "Menyimpan..."
                : `Simpan Perubahan (${po.status === "ORDERED" ? "Tetap Ordered / Incoming" : "Tetap Approved"})`}
            </span>
          </button>
        ) : (
          <>
            <button
              type="button"
              disabled={saving !== null || !canWrite}
              onClick={() => void save(false)}
              className={secondaryBtn}
            >
              <Save className="h-4 w-4" />
              <span>{saving === "draft" ? "Menyimpan..." : "Simpan sebagai Draft"}</span>
            </button>
            <button
              type="button"
              disabled={saving !== null || !canWrite}
              onClick={() => void save(true)}
              className={primaryBtn}
            >
              <Send className="h-4 w-4" />
              <span>
                {saving === "submit"
                  ? "Mengajukan..."
                  : approvalRequired(poPolicy, totals.total)
                    ? "Simpan & Ajukan Approval"
                    : "Simpan & Setujui"}
              </span>
            </button>
          </>
        )}
      </div>
    </div>
  );
}
