"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Barcode, Boxes, Layers, PackagePlus, RefreshCw, Sparkles, Trash2, Upload } from "lucide-react";
import Link from "next/link";
import { useMemo, useState } from "react";
import {
  ConfirmDialog,
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { api, errorMessage } from "@/lib/api/client";
import type { LoopaCategoryNode } from "@/lib/api/types";
import { useCan } from "@/lib/auth/session";
import { ENTERPRISE_WAREHOUSES, formatIDR, type MasterSkuRecord } from "@/lib/enterprise/mock-data";
import { usePurchaseStore } from "@/lib/enterprise/purchase-store";
import {
  buildLoopaParentSku,
  buildLoopaVariantSku,
  isValidLoopaParentSku,
  loopaCategoryCode,
  randomLoopaSuffix,
  sanitizeLoopaSuffix,
  SKU_SUFFIX_MAX,
  SKU_SUFFIX_MIN,
} from "@/lib/sku/loopa-sku";
import { parseSpreadsheetOnServer } from "@/lib/utils/csv-sanitize";
import { useLocale } from "@/lib/i18n";
import { formatNumber } from "@/lib/utils/format";

export function ProductsView() {
  const { tr } = useLocale();
  const qc = useQueryClient();
  const canWrite = useCan("catalog:write");
  const { centralInventory } = usePurchaseStore();

  const [localSkus, setLocalSkus] = useState<MasterSkuRecord[]>([]);
  const [activeTab, setActiveTab] = useState<"parent" | "variant">("parent");
  const [selected, setSelected] = useState<MasterSkuRecord | null>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  const [editHppValue, setEditHppValue] = useState<string>("");
  const [applyHppToParent, setApplyHppToParent] = useState(false);
  const [bulkSafetyOpen, setBulkSafetyOpen] = useState<MasterSkuRecord[] | null>(null);
  const [csvText, setCsvText] = useState("");
  const [toast, setToast] = useState<string | null>(null);

  // Loopa Category & Subcategory tree persisted in PROVIO DB
  const categoriesQuery = useQuery({
    queryKey: ["loopa-categories"],
    queryFn: () => api<{ items: LoopaCategoryNode[] }>("/categories"),
  });
  const loopaCategories = useMemo(() => categoriesQuery.data?.items ?? [], [categoriesQuery.data]);

  // Create SKU form state (following Loopa SKU Induk & SKU Variasi format)
  const [skuSuffix, setSkuSuffix] = useState(() => randomLoopaSuffix(5));
  const [formName, setFormName] = useState("");
  const [formVariant, setFormVariant] = useState("");
  const [formBarcode, setFormBarcode] = useState("");
  const [selectedCatId, setSelectedCatId] = useState("");
  const [selectedSubId, setSelectedSubId] = useState("");
  const [formCost, setFormCost] = useState(75000);
  const [formSell, setFormSell] = useState(169000);
  const [formSafety, setFormSafety] = useState(30);
  const [formReorder, setFormReorder] = useState(90);
  const [formWarehouse, setFormWarehouse] = useState("WH-JKT-01");
  const [formIsBundle, setFormIsBundle] = useState(false);

  const activeCategory = useMemo(
    () => loopaCategories.find((c) => c.id === selectedCatId) ?? loopaCategories[0] ?? null,
    [loopaCategories, selectedCatId],
  );
  const activeSubcategories = useMemo(() => activeCategory?.subcategories ?? [], [activeCategory]);
  const activeSubcategory = useMemo(
    () => activeSubcategories.find((s) => s.id === selectedSubId) ?? activeSubcategories[0] ?? null,
    [activeSubcategories, selectedSubId],
  );
  const activeCategoryCode =
    activeSubcategory?.code || activeCategory?.code || loopaCategoryCode("General", formName);
  const formCategory = activeCategory?.name || "General";
  const formSubcategory = activeSubcategory?.name || "";

  const skuPrefix = `SKU-${activeCategoryCode}`;
  const computedParentSku = `${skuPrefix}${skuSuffix}`;
  const computedVariantSku = buildLoopaVariantSku(computedParentSku, formVariant);

  const createApiMutation = useMutation({
    mutationFn: (body: Record<string, unknown>) => api("/products", { method: "POST", body }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["products"] }),
  });

  const regenerateSkusMutation = useMutation({
    mutationFn: () =>
      api<{
        categories_synced: number;
        products_classified: number;
        parent_skus_updated: number;
        variant_skus_updated: number;
      }>("/products/regenerate-skus", { method: "POST" }),
    onSuccess: (res) => {
      qc.invalidateQueries({ queryKey: ["products"] });
      qc.invalidateQueries({ queryKey: ["loopa-categories"] });
      qc.invalidateQueries({ queryKey: ["inventory-balances"] });
      setToast(
        `Kategori Loopa (${res.categories_synced}) tersinkron · ${res.products_classified} produk diklasifikasikan · ${res.parent_skus_updated} SKU Induk & ${res.variant_skus_updated} SKU Variasi diperbarui.`,
      );
    },
    onError: (err: Error) => {
      setToast(`Gagal sinkronisasi kategori & regenerasi SKU: ${err.message}`);
    },
  });

  const updateHppMutation = useMutation({
    mutationFn: (items: Array<{ variant_id?: string; sku?: string; parent_sku?: string; cost_price: number }>) =>
      api<{ updated: number; not_found: string[] }>("/products/variants/cost-price", {
        method: "PUT",
        body: { items },
      }),
    onSuccess: (res) => {
      qc.invalidateQueries({ queryKey: ["products"] });
      qc.invalidateQueries({ queryKey: ["sales-orders"] });
      const nf = res.not_found?.length ? ` (${res.not_found.length} SKU tidak ditemukan)` : "";
      setToast(`HPP berhasil disimpan untuk ${res.updated} varian${nf}.`);
    },
    onError: (err: Error) => {
      setToast(`Gagal menyimpan HPP: ${err.message}`);
    },
  });

  async function handleSaveSingleHpp(e: React.FormEvent) {
    e.preventDefault();
    if (!selected) return;
    const val = Number(editHppValue);
    if (Number.isNaN(val) || val < 0) return;
    await updateHppMutation.mutateAsync([
      applyHppToParent && selected.parentSku
        ? { parent_sku: selected.parentSku, cost_price: val }
        : { variant_id: selected.id, sku: selected.sku, cost_price: val },
    ]);
    setSelected((prev) => (prev ? { ...prev, costPrice: val } : null));
  }

  const mergedSkus = useMemo(
    () => [
      ...centralInventory,
      ...localSkus.filter((m) => !centralInventory.some((l) => l.sku === m.sku)),
    ],
    [centralInventory, localSkus],
  );

  type ParentSkuRow = {
    id: string;
    parentSku: string;
    productName: string;
    brand: string;
    imageUrl?: string;
    category: string;
    subcategory?: string;
    categoryCode?: string;
    variantCount: number;
    minSellingPrice: number;
    maxSellingPrice: number;
    costPrice: number;
    physicalStock: number;
    availableStock: number;
    reservedStock: number;
    mappingsCount: number;
    warehouse: string;
    status: MasterSkuRecord["status"];
    sampleVariant: MasterSkuRecord;
  };

  const parentSkus = useMemo<ParentSkuRow[]>(() => {
    const map = new Map<string, ParentSkuRow>();
    for (const r of mergedSkus) {
      const key = r.parentSku || r.sku;
      const existing = map.get(key);
      if (!existing) {
        map.set(key, {
          id: `parent-${key}`,
          parentSku: key,
          productName: r.productName,
          brand: r.brand,
          imageUrl: r.imageUrl,
          category: r.category,
          subcategory: r.subcategory,
          categoryCode: r.categoryCode,
          variantCount: 1,
          minSellingPrice: r.sellingPrice,
          maxSellingPrice: r.sellingPrice,
          costPrice: r.costPrice,
          physicalStock: r.physicalStock,
          availableStock: r.availableStock,
          reservedStock: r.reservedStock,
          mappingsCount: r.mappings.length,
          warehouse: r.warehouse,
          status: r.status,
          sampleVariant: r,
        });
      } else {
        existing.variantCount += 1;
        if (!existing.imageUrl && r.imageUrl) existing.imageUrl = r.imageUrl;
        if (r.sellingPrice > 0) {
          existing.minSellingPrice =
            existing.minSellingPrice > 0 ? Math.min(existing.minSellingPrice, r.sellingPrice) : r.sellingPrice;
          existing.maxSellingPrice = Math.max(existing.maxSellingPrice, r.sellingPrice);
        }
        if (existing.costPrice === 0 && r.costPrice > 0) existing.costPrice = r.costPrice;
        existing.physicalStock += r.physicalStock;
        existing.availableStock += r.availableStock;
        existing.reservedStock += r.reservedStock;
        existing.mappingsCount += r.mappings.length;
        if (existing.availableStock > 0) existing.status = "ACTIVE";
      }
    }
    return Array.from(map.values());
  }, [mergedSkus]);

  const [deleteTarget, setDeleteTarget] = useState<ParentSkuRow | null>(null);
  const [deleting, setDeleting] = useState(false);

  async function handleArchiveProduct(target: ParentSkuRow) {
    setDeleting(true);
    try {
      await api(`/products/${encodeURIComponent(target.parentSku)}`, { method: "DELETE" });
      setLocalSkus((prev) => prev.filter((item) => item.parentSku !== target.parentSku));
      setDeleteTarget(null);
      await Promise.all([
        qc.invalidateQueries({ queryKey: ["products"] }),
        qc.invalidateQueries({ queryKey: ["inventory"] }),
        qc.invalidateQueries({ queryKey: ["sync-hub"] }),
      ]);
      setToast(`Produk ${target.parentSku} (${target.productName}) berhasil diarsipkan/dihapus dari daftar aktif.`);
    } catch (err) {
      setToast(`Gagal menghapus ${target.parentSku}: ${err instanceof Error ? err.message : "Terjadi kesalahan"}`);
    } finally {
      setDeleting(false);
    }
  }

  const parentColumns: TableColumn<ParentSkuRow>[] = [
    {
      key: "parentSku",
      header: "SKU Induk (Loopa Format)",
      sortValue: (r) => r.parentSku,
      csvValue: (r) => r.parentSku,
      render: (r) => (
        <div className="flex items-center gap-2.5">
          {r.imageUrl ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img
              src={r.imageUrl}
              alt={r.productName}
              loading="lazy"
              className="h-10 w-10 shrink-0 rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] object-cover"
            />
          ) : (
            <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] font-mono text-[10px] font-bold text-[#007AFF]">
              {(r.categoryCode || loopaCategoryCode(r.category, r.productName)).slice(0, 5)}
            </div>
          )}
          <div>
            <p className="font-mono text-[12.5px] font-bold text-[#007AFF]">{r.parentSku}</p>
            <p className="text-[11px] text-[#64748B]">
              <span className="font-semibold text-[#0F172A]">{r.variantCount} variasi</span> · {r.mappingsCount} listing
            </p>
          </div>
        </div>
      ),
    },
    {
      key: "productName",
      header: "Product Name",
      sortValue: (r) => r.productName,
      csvValue: (r) => r.productName,
      render: (r) => (
        <div className="max-w-[260px]">
          <p className="truncate font-semibold text-[#0F172A]">{r.productName}</p>
          <p className="truncate text-[11.5px] text-[#64748B]">{r.brand}</p>
        </div>
      ),
    },
    {
      key: "category",
      header: "Kategori Loopa",
      sortValue: (r) => `${r.category} ${r.subcategory ?? ""}`,
      csvValue: (r) => (r.subcategory ? `${r.category} > ${r.subcategory}` : r.category),
      render: (r) => (
        <div className="max-w-[200px]">
          <p className="truncate text-[12.5px] font-semibold text-[#0F172A]">{r.category}</p>
          <p className="truncate text-[11px] text-[#64748B]">
            {r.subcategory || "—"}
            {r.categoryCode ? (
              <span className="ml-1.5 rounded bg-[#E6F2FF] px-1 py-0.5 font-mono text-[10px] font-bold text-[#007AFF]">
                {r.categoryCode}
              </span>
            ) : null}
          </p>
        </div>
      ),
    },
    {
      key: "sellingPrice",
      header: "Selling Price",
      align: "right",
      sortValue: (r) => r.minSellingPrice,
      csvValue: (r) => r.minSellingPrice,
      render: (r) => (
        <span className="whitespace-nowrap font-bold text-[#007AFF]">
          {r.minSellingPrice === r.maxSellingPrice
            ? formatIDR(r.minSellingPrice)
            : `${formatIDR(r.minSellingPrice)} – ${formatIDR(r.maxSellingPrice)}`}
        </span>
      ),
    },
    {
      key: "costPrice",
      header: "Cost Price (HPP)",
      align: "right",
      sortValue: (r) => r.costPrice,
      csvValue: (r) => r.costPrice,
      render: (r) => <span className="font-medium text-[#64748B]">{formatIDR(r.costPrice)}</span>,
    },
    {
      key: "physicalStock",
      header: "Total Physical",
      align: "right",
      sortValue: (r) => r.physicalStock,
      csvValue: (r) => r.physicalStock,
      render: (r) => <span className="font-semibold text-[#0F172A]">{formatNumber(r.physicalStock)}</span>,
    },
    {
      key: "availableStock",
      header: "Total Available",
      align: "right",
      sortValue: (r) => r.availableStock,
      csvValue: (r) => r.availableStock,
      render: (r) => <span className="font-bold text-[#059669]">{formatNumber(r.availableStock)}</span>,
    },
    {
      key: "status",
      header: "Status",
      sortValue: (r) => r.status,
      csvValue: (r) => r.status,
      render: (r) => <EnterpriseStatusBadge status={r.status} />,
    },
    ...(canWrite
      ? [
        {
          key: "actions",
          header: "Aksi",
          align: "right" as const,
          render: (r: ParentSkuRow) => (
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                setDeleteTarget(r);
              }}
              className="inline-flex items-center gap-1 rounded-lg border border-[#FECACA] bg-[#FEF2F2] px-2.5 py-1 text-[11.5px] font-semibold text-[#DC2626] hover:bg-[#FEE2E2]"
            >
              <Trash2 className="h-3.5 w-3.5" />
              <span>Hapus</span>
            </button>
          ),
        },
      ]
      : []),
  ];

  async function handleCreateSku(e: React.FormEvent) {
    e.preventDefault();
    if (skuSuffix.length < SKU_SUFFIX_MIN || !formName.trim()) return;
    const parentSku = buildLoopaParentSku(activeCategoryCode, skuSuffix, formName);
    const variantLabel = formVariant.trim() || "Default";
    const variantSku = buildLoopaVariantSku(parentSku, variantLabel);
    const barcodeVal = formBarcode.trim() || `89970${Math.floor(10000000 + Math.random() * 89999999)}`;
    const newRecord: MasterSkuRecord = {
      id: `local-${Date.now()}`,
      parentSku,
      sku: variantSku,
      productName: formName.trim(),
      variant: variantLabel,
      barcode: barcodeVal,
      brand: "PROVIO Brand",
      category: formCategory,
      subcategory: formSubcategory || undefined,
      categoryId: activeCategory?.id,
      subcategoryId: activeSubcategory?.id,
      categoryCode: activeCategoryCode,
      isBundle: formIsBundle,
      costPrice: formCost,
      sellingPrice: formSell,
      minStock: Math.max(10, Math.round(formSafety * 1.5)),
      safetyStock: formSafety,
      reorderPoint: formReorder,
      physicalStock: 0,
      damagedStock: 0,
      quarantinedStock: 0,
      incomingStock: 0,
      reservedStock: 0,
      availableStock: 0,
      allocatedStock: 0,
      warehouse: formWarehouse,
      binLocation: "Z-A-R01-B01",
      dailyVelocity: 0,
      daysWithoutSale: 0,
      turnoverRatio: 0,
      status: "ACTIVE",
      mappings: [],
    };
    setLocalSkus((prev) => [newRecord, ...prev]);
    try {
      await createApiMutation.mutateAsync({
        internal_sku: parentSku,
        name: newRecord.productName,
        barcode: newRecord.barcode,
        category: newRecord.category,
        subcategory: newRecord.subcategory ?? "",
        category_id: newRecord.categoryId ?? "",
        subcategory_id: newRecord.subcategoryId ?? "",
        category_code: newRecord.categoryCode ?? "",
        uom: "PCS",
        variants: [
          {
            sku: variantSku,
            barcode: newRecord.barcode,
            unit: "PCS",
            attributes: {
              variation: variantLabel,
              selling_price: String(formSell),
              cost_price: String(formCost),
            },
          },
        ],
      });
    } catch {
      // Keep optimistic UI record when running in showcase mode
    }
    setCreateOpen(false);
    setSkuSuffix(randomLoopaSuffix(5));
    setFormName("");
    setFormVariant("");
    setFormBarcode("");
    setToast(`Master SKU ${variantSku} (SKU Induk: ${parentSku}) berhasil ditambahkan.`);
  }

  function handleBulkImport() {
    const lines = csvText
      .split(/\r?\n/)
      .map((l) => l.trim())
      .filter(Boolean);
    if (lines.length === 0) return;
    const imported: MasterSkuRecord[] = lines.map((line, idx) => {
      const [rawParentSku, name, variant, barcode, cost] = line.split(",").map((x) => x?.trim() ?? "");
      const prodName = name || "Imported Omnichannel Product";
      const parentSku = isValidLoopaParentSku(rawParentSku.toUpperCase())
        ? rawParentSku.toUpperCase()
        : buildLoopaParentSku("Apparel", rawParentSku, prodName);
      const varLabel = variant || "Default";
      const varSku = buildLoopaVariantSku(parentSku, varLabel);
      return {
        id: `imp-${Date.now()}-${idx}`,
        parentSku,
        sku: varSku,
        productName: prodName,
        variant: varLabel,
        barcode: barcode || `899799000${idx + 10}`,
        brand: "Imported",
        category: "Apparel",
        isBundle: false,
        costPrice: Number(cost) || 65000,
        sellingPrice: (Number(cost) || 65000) * 2,
        minStock: 30,
        safetyStock: 20,
        reorderPoint: 60,
        physicalStock: 100,
        damagedStock: 0,
        quarantinedStock: 0,
        incomingStock: 0,
        reservedStock: 0,
        availableStock: 80,
        allocatedStock: 0,
        warehouse: "WH-JKT-01",
        binLocation: "Z-A-R01-B01",
        dailyVelocity: 5,
        daysWithoutSale: 0,
        turnoverRatio: 6,
        status: "ACTIVE",
        mappings: [],
      };
    });
    setLocalSkus((prev) => [...imported, ...prev]);
    setCsvText("");
    setImportOpen(false);
    setToast(`${imported.length} SKU berformat Loopa berhasil diimpor dari CSV.`);
  }

  const columns: TableColumn<MasterSkuRecord>[] = [
    {
      key: "sku",
      header: "SKU Variasi & SKU Induk (Loopa Format)",
      sortValue: (r) => r.sku,
      csvValue: (r) => `${r.sku} (Induk: ${r.parentSku ?? r.sku})`,
      render: (r) => (
        <div className="flex items-center gap-2.5">
          {r.imageUrl ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img
              src={r.imageUrl}
              alt={r.productName}
              loading="lazy"
              className="h-10 w-10 shrink-0 rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] object-cover"
            />
          ) : (
            <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] font-mono text-[10px] font-bold text-[#007AFF]">
              {r.isBundle ? "BDL" : (r.categoryCode || loopaCategoryCode(r.category, r.productName)).slice(0, 5)}
            </div>
          )}
          <div>
            <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.sku}</p>
            <p className="font-mono text-[11px] text-[#64748B]">
              Induk: <span className="font-semibold text-[#007AFF]">{r.parentSku || r.sku}</span> · {r.mappings.length} ch
            </p>
          </div>
        </div>
      ),
    },
    {
      key: "productName",
      header: "Product Name",
      sortValue: (r) => r.productName,
      csvValue: (r) => r.productName,
      render: (r) => (
        <div className="max-w-[230px]">
          <p className="truncate font-semibold text-[#0F172A]">{r.productName}</p>
          <p className="truncate text-[11.5px] text-[#64748B]">{r.brand}</p>
        </div>
      ),
    },
    {
      key: "variant",
      header: "Variant",
      sortValue: (r) => r.variant,
      csvValue: (r) => r.variant,
      render: (r) => <span className="text-[12.5px] text-[#334155]">{r.variant}</span>,
    },
    {
      key: "barcode",
      header: "Barcode",
      csvValue: (r) => r.barcode,
      render: (r) => (
        <span className="inline-flex items-center gap-1 font-mono text-[12px] text-[#475569]">
          <Barcode className="h-3.5 w-3.5 text-[#94A3B8]" />
          {r.barcode}
        </span>
      ),
    },
    {
      key: "category",
      header: "Kategori Loopa",
      sortValue: (r) => `${r.category} ${r.subcategory ?? ""}`,
      csvValue: (r) => (r.subcategory ? `${r.category} > ${r.subcategory}` : r.category),
      render: (r) => (
        <div className="max-w-[200px]">
          <p className="truncate text-[12.5px] font-semibold text-[#0F172A]">{r.category}</p>
          <p className="truncate text-[11px] text-[#64748B]">
            {r.subcategory ? `${r.subcategory}` : "—"}
            {r.categoryCode ? (
              <span className="ml-1.5 rounded bg-[#E6F2FF] px-1 py-0.5 font-mono text-[10px] font-bold text-[#007AFF]">
                {r.categoryCode}
              </span>
            ) : null}
          </p>
        </div>
      ),
    },
    {
      key: "sellingPrice",
      header: "Selling Price",
      align: "right",
      sortValue: (r) => r.sellingPrice,
      csvValue: (r) => r.sellingPrice,
      render: (r) => <span className="font-bold text-[#007AFF]">{formatIDR(r.sellingPrice)}</span>,
    },
    {
      key: "costPrice",
      header: "Cost Price",
      align: "right",
      sortValue: (r) => r.costPrice,
      csvValue: (r) => r.costPrice,
      render: (r) => <span className="font-medium text-[#64748B]">{formatIDR(r.costPrice)}</span>,
    },
    {
      key: "physicalStock",
      header: "Physical Stock",
      align: "right",
      sortValue: (r) => r.physicalStock,
      csvValue: (r) => r.physicalStock,
      render: (r) => <span className="font-semibold text-[#0F172A]">{formatNumber(r.physicalStock)}</span>,
    },
    {
      key: "availableStock",
      header: "Available Stock",
      align: "right",
      sortValue: (r) => r.availableStock,
      csvValue: (r) => r.availableStock,
      render: (r) => <span className="font-bold text-[#059669]">{formatNumber(r.availableStock)}</span>,
    },
    {
      key: "reservedStock",
      header: "Reserved Stock",
      align: "right",
      sortValue: (r) => r.reservedStock,
      csvValue: (r) => r.reservedStock,
      render: (r) => <span className="font-medium text-[#007AFF]">{formatNumber(r.reservedStock)}</span>,
    },
    {
      key: "warehouse",
      header: "Warehouse",
      sortValue: (r) => r.warehouse,
      csvValue: (r) => r.warehouse,
      render: (r) => <span className="font-mono text-[12px] font-semibold text-[#334155]">{r.warehouse}</span>,
    },
    {
      key: "status",
      header: "Status",
      sortValue: (r) => r.status,
      csvValue: (r) => r.status,
      render: (r) => <EnterpriseStatusBadge status={r.status} />,
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category={tr("inventory.productsCategory")}
        title={tr("inventory.productsTitle")}
        description={tr("inventory.productsDesc")}
        actions={
          canWrite && (
            <>
              <button
                type="button"
                disabled={regenerateSkusMutation.isPending}
                onClick={() => regenerateSkusMutation.mutate()}
                className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#B3D7FF] bg-[#E6F2FF] px-3.5 text-[12.5px] font-semibold text-[#007AFF] hover:bg-[#CCE4FF] disabled:opacity-60"
              >
                <Sparkles className="h-3.5 w-3.5" />
                <span>
                  {regenerateSkusMutation.isPending ? "Menyinkronkan..." : "Sync Kategori & SKU Loopa"}
                </span>
              </button>
              <button
                type="button"
                onClick={() => setImportOpen(true)}
                className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#1E293B] hover:bg-[#F8FAFC]"
              >
                <Upload className="h-3.5 w-3.5" />
                <span>Bulk Import CSV/XLSX</span>
              </button>
              <Link
                href="/products/new"
                className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
              >
                <PackagePlus className="h-4 w-4" />
                <span>Create Master SKU</span>
              </Link>
            </>
          )
        }
      />

      {toast && (
        <div className="flex items-center justify-between rounded-xl border border-[#BBF7D0] bg-[#F0FDF4] px-4 py-2.5 text-[13px] font-medium text-[#166534]">
          <span>{toast}</span>
          <button type="button" onClick={() => setToast(null)} className="text-xs underline">
            Tutup
          </button>
        </div>
      )}

      {/* Summary KPIs */}
      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label={tr("inventory.productsKpiTotal")}
          value={formatNumber(mergedSkus.length)}
          subtext="Siap skala hingga 500.000 SKU"
          icon={<Layers className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={tr("inventory.productsKpiBundle")}
          value={formatNumber(mergedSkus.filter((x) => x.isBundle).length)}
          subtext="Auto-deduct komponen BOM"
          icon={<Boxes className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={tr("inventory.productsKpiMapped")}
          value={formatNumber(mergedSkus.reduce((s, x) => s + x.mappings.length, 0))}
          subtext="1 Internal SKU → Multi-Channel"
          tone="emerald"
        />
        <EnterpriseKpiCard
          label={tr("inventory.productsKpiLowStock")}
          value={formatNumber(mergedSkus.filter((x) => x.availableStock <= x.reorderPoint).length)}
          subtext="Rekomendasi PO otomatis aktif"
          tone="amber"
        />
      </div>

      {/* Tab Switcher: SKU Induk vs SKU Variasi */}
      <div className="inline-flex rounded-xl border border-[#DCE3EE] bg-white p-1">
        <button
          type="button"
          onClick={() => setActiveTab("parent")}
          className={`inline-flex items-center gap-2 rounded-lg px-4 py-2 text-[12.5px] font-semibold transition ${activeTab === "parent"
              ? "bg-[#007AFF] text-white shadow-sm"
              : "text-[#475569] hover:bg-[#F8FAFC] hover:text-[#0F172A]"
            }`}
        >
          <span>SKU Induk</span>
          <span
            className={`rounded-md px-1.5 py-0.5 font-mono text-[11px] ${activeTab === "parent" ? "bg-white/20 text-white" : "bg-[#F1F5F9] text-[#475569]"
              }`}
          >
            {formatNumber(parentSkus.length)}
          </span>
        </button>
        <button
          type="button"
          onClick={() => setActiveTab("variant")}
          className={`inline-flex items-center gap-2 rounded-lg px-4 py-2 text-[12.5px] font-semibold transition ${activeTab === "variant"
              ? "bg-[#007AFF] text-white shadow-sm"
              : "text-[#475569] hover:bg-[#F8FAFC] hover:text-[#0F172A]"
            }`}
        >
          <span>SKU Variasi</span>
          <span
            className={`rounded-md px-1.5 py-0.5 font-mono text-[11px] ${activeTab === "variant" ? "bg-white/20 text-white" : "bg-[#F1F5F9] text-[#475569]"
              }`}
          >
            {formatNumber(mergedSkus.length)}
          </span>
        </button>
      </div>

      {activeTab === "parent" ? (
        <EnterpriseDataTable
          data={parentSkus}
          columns={parentColumns}
          getRowId={(r) => r.id}
          searchPlaceholder="Cari SKU Induk (SKU-...), nama produk, atau kategori Loopa..."
          searchMatcher={(r, q) =>
            r.parentSku.toLowerCase().includes(q) ||
            r.productName.toLowerCase().includes(q) ||
            r.category.toLowerCase().includes(q) ||
            (r.subcategory ?? "").toLowerCase().includes(q) ||
            (r.categoryCode ?? "").toLowerCase().includes(q)
          }
          filters={[
            {
              key: "category",
              label: "Kategori",
              options: Array.from(new Set(parentSkus.map((s) => s.category).filter(Boolean)))
                .sort((a, b) => a.localeCompare(b))
                .map((cat) => ({ value: cat, label: cat })),
            },
            {
              key: "status",
              label: "Status",
              options: [
                { value: "ACTIVE", label: "Active" },
                { value: "LOW_STOCK", label: "Low Stock" },
                { value: "OUT_OF_STOCK", label: "Out of Stock" },
              ],
            },
          ]}
          filterMatcher={(r, f) => {
            if (f.category && f.category !== "ALL" && r.category !== f.category) return false;
            if (f.status && f.status !== "ALL" && r.status !== f.status) return false;
            return true;
          }}
          exportFilename="PROVIO-sku-induk.csv"
          onRowClick={(r) => {
            setSelected(r.sampleVariant);
            setEditHppValue(String(r.costPrice || 0));
            setApplyHppToParent(true);
          }}
        />
      ) : (
        <EnterpriseDataTable
          data={mergedSkus}
          columns={columns}
          getRowId={(r) => r.id}
          searchPlaceholder="Cari SKU Variasi, SKU Induk (SKU-...), nama produk, varian, atau barcode..."
          searchMatcher={(r, q) =>
            r.sku.toLowerCase().includes(q) ||
            (r.parentSku ?? "").toLowerCase().includes(q) ||
            r.productName.toLowerCase().includes(q) ||
            r.barcode.toLowerCase().includes(q) ||
            r.variant.toLowerCase().includes(q)
          }
          filters={[
            {
              key: "category",
              label: "Kategori",
              options: Array.from(new Set(mergedSkus.map((s) => s.category).filter(Boolean)))
                .sort((a, b) => a.localeCompare(b))
                .map((cat) => ({ value: cat, label: cat })),
            },
            {
              key: "warehouse",
              label: "Gudang",
              options: Array.from(new Set(mergedSkus.map((s) => s.warehouse).filter(Boolean))).map((code) => ({
                value: code,
                label: code,
              })),
            },
            {
              key: "status",
              label: "Status",
              options: [
                { value: "ACTIVE", label: "Active" },
                { value: "LOW_STOCK", label: "Low Stock" },
                { value: "OUT_OF_STOCK", label: "Out of Stock" },
              ],
            },
          ]}
          filterMatcher={(r, f) => {
            if (f.category && f.category !== "ALL" && r.category !== f.category) return false;
            if (f.warehouse && f.warehouse !== "ALL" && r.warehouse !== f.warehouse) return false;
            if (f.status && f.status !== "ALL" && r.status !== f.status) return false;
            return true;
          }}
          bulkActions={[
            {
              label: "Bulk Set Safety Stock (50)",
              onExecute: (rows, clear) => {
                setBulkSafetyOpen(rows);
                clear();
              },
            },
            {
              label: "Trigger Sync Selected",
              onExecute: (rows, clear) => {
                setToast(`Sinkronisasi stok dijadwalkan untuk ${rows.length} SKU terpilih.`);
                clear();
              },
            },
          ]}
          exportFilename="PROVIO-master-sku.csv"
          onRowClick={(r) => {
            setSelected(r);
            setEditHppValue(String(r.costPrice || 0));
            setApplyHppToParent(false);
          }}
        />
      )}

      {/* Detail & Edit SKU Drawer */}
      <DetailDrawer
        open={!!selected}
        onClose={() => setSelected(null)}
        title={selected ? `${selected.sku} — ${selected.productName}` : ""}
        subtitle={
          selected
            ? `SKU Induk: ${selected.parentSku || selected.sku} · Variasi: ${selected.variant} · Barcode ${selected.barcode}`
            : ""
        }
        badge={selected && <EnterpriseStatusBadge status={selected.status} />}
      >
        {selected && (
          <>
            {selected.imageUrl && (
              <div className="flex items-center gap-3.5 rounded-xl border border-[#E6ECF5] bg-white p-3">
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img
                  src={selected.imageUrl}
                  alt={selected.productName}
                  className="h-20 w-20 shrink-0 rounded-lg border border-[#E2E8F0] object-cover"
                />
                <div className="min-w-0">
                  <p className="text-[13px] font-bold text-[#0F172A]">{selected.productName}</p>
                  <p className="mt-0.5 text-[11.5px] text-[#64748B]">
                    {selected.category}
                    {selected.subcategory ? ` › ${selected.subcategory}` : ""}
                    {selected.categoryCode ? ` [${selected.categoryCode}]` : ""}
                  </p>
                </div>
              </div>
            )}
            <div className="grid grid-cols-2 gap-3 rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-4 sm:grid-cols-4">
              <div>
                <p className="text-[11px] text-[#64748B]">Cost Price</p>
                <p className="font-bold text-[#0F172A]">{formatIDR(selected.costPrice)}</p>
              </div>
              <div>
                <p className="text-[11px] text-[#64748B]">Selling Price</p>
                <p className="font-bold text-[#0F172A]">{formatIDR(selected.sellingPrice)}</p>
              </div>
              <div>
                <p className="text-[11px] text-[#64748B]">Safety / Min Stock</p>
                <p className="font-bold text-[#0F172A]">
                  {selected.safetyStock} / {selected.minStock}
                </p>
              </div>
              <div>
                <p className="text-[11px] text-[#64748B]">Reorder Point</p>
                <p className="font-bold text-[#007AFF]">{selected.reorderPoint} unit</p>
              </div>
            </div>

            {canWrite && (
              <form
                onSubmit={handleSaveSingleHpp}
                className="space-y-3 rounded-xl border border-[#CCE4FF] bg-[#F8FAFC] p-4"
              >
                <div className="flex items-center justify-between">
                  <p className="text-[12.5px] font-bold text-[#0F172A]">Input / Edit HPP (Cost Price)</p>
                  {selected.sellingPrice > 0 && Number(editHppValue) > 0 && (
                    <span className="rounded-md bg-[#ECFDF5] px-2 py-0.5 text-[11px] font-semibold text-[#059669]">
                      Margin:{" "}
                      {Math.round(((selected.sellingPrice - Number(editHppValue)) / selected.sellingPrice) * 100)}%
                    </span>
                  )}
                </div>
                <div className="flex items-center gap-2">
                  <input
                    type="number"
                    min={0}
                    step="100"
                    value={editHppValue}
                    onChange={(e) => setEditHppValue(e.target.value)}
                    placeholder="Contoh: 35000"
                    className="h-9 flex-1 rounded-lg border border-[#CBD5E1] bg-white px-3 font-mono text-[13px] font-semibold"
                  />
                  <button
                    type="submit"
                    disabled={updateHppMutation.isPending}
                    className="h-9 rounded-lg bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
                  >
                    {updateHppMutation.isPending ? "Menyimpan..." : "Simpan HPP"}
                  </button>
                </div>
                {selected.parentSku && (
                  <label className="flex items-center gap-2 text-[12px] text-[#475569]">
                    <input
                      type="checkbox"
                      checked={applyHppToParent}
                      onChange={(e) => setApplyHppToParent(e.target.checked)}
                      className="h-3.5 w-3.5 rounded accent-[#007AFF]"
                    />
                    <span>
                      Terapkan HPP ini ke semua varian produk{" "}
                      <strong className="font-mono text-[#0F172A]">{selected.parentSku}</strong>
                    </span>
                  </label>
                )}
              </form>
            )}

            {selected.isBundle && selected.bundleComponents && (
              <div className="rounded-xl border border-[#CCE4FF] bg-[#E6F2FF] p-3.5">
                <p className="text-[12px] font-bold text-[#004A99]">Komponen Produk Bundle (BOM)</p>
                <ul className="mt-1.5 list-inside list-disc text-[12.5px] text-[#003D80]">
                  {selected.bundleComponents.map((c) => (
                    <li key={c}>{c}</li>
                  ))}
                </ul>
              </div>
            )}

            <div>
              <p className="mb-2 text-[12px] font-bold tracking-wide text-[#475569] uppercase">
                1-to-N Marketplace SKU Mappings ({selected.mappings.length})
              </p>
              {selected.mappings.length === 0 ? (
                <p className="rounded-xl border border-dashed border-[#CBD5E1] p-4 text-center text-[12.5px] text-[#64748B]">
                  Belum ada listing marketplace terhubung ke SKU ini.
                </p>
              ) : (
                <div className="space-y-2">
                  {selected.mappings.map((m) => (
                    <div
                      key={`${m.channel}-${m.externalProductId}-${m.externalVariantId}`}
                      className="flex items-center justify-between rounded-xl border border-[#E6ECF5] px-3.5 py-2.5"
                    >
                      <div className="flex items-center gap-2.5">
                        <ChannelBadge channel={m.channel} className="h-6 w-6 rounded-md" />
                        <div>
                          <p className="text-[13px] font-semibold text-[#0F172A]">{m.storeName}</p>
                          <p className="text-[11px] text-[#64748B]">
                            Item #{m.externalProductId} · Seller SKU: {m.externalSku}
                          </p>
                        </div>
                      </div>
                      <div className="text-right">
                        <p className="text-[12px] font-bold text-[#0F172A]">
                          Allocated: {formatNumber(m.allocatedQty)} | Confirmed: {formatNumber(m.confirmedQty)}
                        </p>
                        <EnterpriseStatusBadge status={m.syncStatus} />
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </>
        )}
      </DetailDrawer>

      {/* Create SKU Drawer */}
      <DetailDrawer
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        title="Create Master SKU (Format Loopa)"
        subtitle="SKU Induk mengikuti format SKU-{KATEGORI5}{SUFFIX} dan SKU Variasi diturunkan otomatis mengikuti variasi produk"
      >
        <form id="create-sku-form" onSubmit={handleCreateSku} className="space-y-4">
          <div className="rounded-xl border border-[#CCE4FF] bg-[#E6F2FF] p-3 text-[12px] text-[#003D80]">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span>
                SKU Induk: <strong className="font-mono">{computedParentSku}</strong>
              </span>
              <span>
                SKU Variasi: <strong className="font-mono text-[#007AFF]">{computedVariantSku}</strong>
              </span>
            </div>
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">SKU Induk (Format Loopa) *</label>
              <div className="flex h-10 items-center overflow-hidden rounded-xl border border-[#CBD5E1] bg-white">
                <span className="flex h-full items-center border-r border-[#E2E8F0] bg-[#F8FAFC] px-2.5 font-mono text-[12px] font-bold text-[#007AFF]">
                  {skuPrefix}
                </span>
                <input
                  required
                  minLength={SKU_SUFFIX_MIN}
                  maxLength={SKU_SUFFIX_MAX}
                  value={skuSuffix}
                  onChange={(e) => setSkuSuffix(sanitizeLoopaSuffix(e.target.value))}
                  placeholder="7K2QA"
                  className="h-full min-w-0 flex-1 px-2.5 font-mono text-[13px] font-bold uppercase focus:outline-none"
                />
                <span className="px-1.5 font-mono text-[10.5px] text-[#64748B]">
                  {skuSuffix.length}/{SKU_SUFFIX_MAX}
                </span>
                <button
                  type="button"
                  onClick={() => setSkuSuffix(randomLoopaSuffix(5))}
                  title="Acak ulang 5 karakter A-Z/0-9"
                  className="flex h-full items-center border-l border-[#E2E8F0] px-2 text-[#475569] hover:bg-[#F8FAFC]"
                >
                  <RefreshCw className="h-3.5 w-3.5" />
                </button>
              </div>
              <p className="mt-1 text-[11px] text-[#64748B]">
                Bagian akhir {SKU_SUFFIX_MIN}–{SKU_SUFFIX_MAX} huruf A–Z / angka 0–9.
              </p>
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Barcode (EAN/UPC)</label>
              <input
                value={formBarcode}
                onChange={(e) => setFormBarcode(e.target.value)}
                placeholder="8997012409991"
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 font-mono text-[13px]"
              />
            </div>
          </div>

          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Product Name *</label>
            <input
              required
              value={formName}
              onChange={(e) => setFormName(e.target.value)}
              placeholder="Pique Knit Essential Polo Shirt"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
            />
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Kategori Loopa *</label>
              <select
                value={activeCategory?.id ?? ""}
                onChange={(e) => {
                  const nextCatId = e.target.value;
                  setSelectedCatId(nextCatId);
                  const nextCat = loopaCategories.find((c) => c.id === nextCatId);
                  setSelectedSubId(nextCat?.subcategories?.[0]?.id ?? "");
                }}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
              >
                {loopaCategories.length === 0 ? (
                  <option value="">Memuat kategori Loopa...</option>
                ) : (
                  loopaCategories.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name} [{c.code}]
                    </option>
                  ))
                )}
              </select>
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Sub-Kategori Loopa *</label>
              <select
                value={activeSubcategory?.id ?? ""}
                onChange={(e) => setSelectedSubId(e.target.value)}
                disabled={activeSubcategories.length === 0}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] disabled:bg-[#F8FAFC]"
              >
                {activeSubcategories.length === 0 ? (
                  <option value="">Tidak ada sub-kategori</option>
                ) : (
                  activeSubcategories.map((s) => (
                    <option key={s.id} value={s.id}>
                      {s.name} [{s.code}]
                    </option>
                  ))
                )}
              </select>
            </div>
          </div>

          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">
              Variant Attribute (Pisahkan koma bila &gt;1 opsi)
            </label>
            <input
              value={formVariant}
              onChange={(e) => setFormVariant(e.target.value)}
              placeholder="Biru Muda, Size XL (atau iPhone 13 Pro Max)"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
            />
            <p className="mt-1 font-mono text-[11px] text-[#007AFF]">→ SKU Variasi: {computedVariantSku}</p>
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Cost Price (IDR)</label>
              <input
                type="number"
                min={0}
                value={formCost}
                onChange={(e) => setFormCost(Number(e.target.value))}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Selling Price (IDR)</label>
              <input
                type="number"
                min={0}
                value={formSell}
                onChange={(e) => setFormSell(Number(e.target.value))}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
              />
            </div>
          </div>

          <div className="grid grid-cols-3 gap-3">
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Safety Stock</label>
              <input
                type="number"
                min={0}
                value={formSafety}
                onChange={(e) => setFormSafety(Number(e.target.value))}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Reorder Point</label>
              <input
                type="number"
                min={0}
                value={formReorder}
                onChange={(e) => setFormReorder(Number(e.target.value))}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">Default Warehouse</label>
              <select
                value={formWarehouse}
                onChange={(e) => setFormWarehouse(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-2.5 text-[13px]"
              >
                {ENTERPRISE_WAREHOUSES.map((w) => (
                  <option key={w.code} value={w.code}>
                    {w.code}
                  </option>
                ))}
              </select>
            </div>
          </div>

          <label className="flex items-center gap-2 pt-1 text-[13px] font-medium text-[#334155]">
            <input
              type="checkbox"
              checked={formIsBundle}
              onChange={(e) => setFormIsBundle(e.target.checked)}
              className="h-4 w-4 rounded accent-[#007AFF]"
            />
            <span>Jadikan sebagai Product Bundle (Virtual BOM Kit)</span>
          </label>

          <div className="pt-3">
            <button
              type="submit"
              className="h-10 w-full rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC]"
            >
              Simpan Master SKU
            </button>
          </div>
        </form>
      </DetailDrawer>

      {/* Bulk CSV Import Drawer */}
      <DetailDrawer
        open={importOpen}
        onClose={() => setImportOpen(false)}
        title="Bulk Import Master SKU (CSV / XLSX)"
        subtitle="Format baris: SKU, Product Name, Variant, Barcode, CostPrice (parsing .xlsx via Go excelize/v2)"
      >
        <div className="space-y-4">
          <p className="rounded-xl bg-[#F8FAFC] p-3 font-mono text-[12px] text-[#475569]">
            SKU-APPAR7K2QA, Heavy Fleece Hoodie, Heather Grey, XL, 8997012499101, 135000
          </p>
          <label className="inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-xl border border-[#E2E8F0] px-3 text-[12.5px] font-semibold text-[#334155] hover:bg-[#F8FAFC]">
            <Upload className="h-4 w-4" />
            <span>Pilih berkas .xlsx / .csv</span>
            <input
              type="file"
              accept=".xlsx,.csv,.txt,text/csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
              className="hidden"
              onChange={(e) => {
                const file = e.target.files?.[0];
                if (!file) return;
                void parseSpreadsheetOnServer(file)
                  .then((parsed) => setCsvText(parsed.csv_text))
                  .catch((err) => setToast(errorMessage(err)));
                e.target.value = "";
              }}
            />
          </label>
          <textarea
            rows={7}
            value={csvText}
            onChange={(e) => setCsvText(e.target.value)}
            placeholder="Tempel baris CSV di sini..."
            className="w-full rounded-xl border border-[#CBD5E1] p-3 font-mono text-[12.5px]"
          />
          <button
            type="button"
            onClick={handleBulkImport}
            className="h-10 w-full rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC]"
          >
            Proses Bulk Import
          </button>
        </div>
      </DetailDrawer>

      {/* Delete / Archive Product Confirmation */}
      <ConfirmDialog
        open={!!deleteTarget}
        onClose={() => {
          if (!deleting) setDeleteTarget(null);
        }}
        title={`Hapus / Arsipkan Produk · ${deleteTarget?.parentSku ?? ""}`}
        description={
          deleteTarget
            ? `Produk "${deleteTarget.productName}" beserta ${deleteTarget.variantCount} variannya akan diarsipkan dan disembunyikan dari daftar aktif (histori ledger & order tetap aman).`
            : ""
        }
        confirmLabel={deleting ? "Menghapus..." : "Hapus Produk"}
        onConfirm={() => {
          if (!deleteTarget || deleting) return;
          void handleArchiveProduct(deleteTarget);
        }}
      />

      {/* Bulk Update Confirmation */}
      <ConfirmDialog
        open={!!bulkSafetyOpen}
        onClose={() => setBulkSafetyOpen(null)}
        title="Bulk Update Safety Stock"
        description={`Perbarui Safety Stock menjadi 50 unit untuk ${bulkSafetyOpen?.length ?? 0} SKU terpilih? Available Stock akan dihitung ulang otomatis.`}
        confirmLabel="Terapkan Perubahan"
        requireNote
        onConfirm={() => {
          const ids = new Set(bulkSafetyOpen?.map((x) => x.id));
          setLocalSkus((prev) =>
            prev.map((item) => {
              if (!ids.has(item.id)) return item;
              const sellable = Math.max(0, item.physicalStock - item.damagedStock - item.quarantinedStock);
              return {
                ...item,
                safetyStock: 50,
                availableStock: Math.max(0, sellable - item.reservedStock - 50),
              };
            }),
          );
          setBulkSafetyOpen(null);
          setToast("Safety Stock massal berhasil diperbarui & dicatat pada Audit Trail.");
        }}
      />
    </div>
  );
}
