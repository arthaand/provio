"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, ArrowRight, Boxes, Check, CheckCircle2, Clock, Columns3, Coins, Copy, FileDown, Link2, Loader2, PackageX, Save, Search, Send, Sliders, X } from "lucide-react";
import Link from "next/link";
import { createPortal } from "react-dom";
import { useEffect, useMemo, useRef, useState } from "react";
import { DemandShell, PaginationFooter, useDemandEngine } from "@/features/demand/demand-shell";
import {
  formatPctID,
  priorityText,
  profitImpactHelp,
  PROFIT_PRIORITIES,
  ProfitImpact,
  type ProfitPriority,
} from "@/features/demand/profit-priority";
import { fmtIDR, type SKUDemandProfile } from "@/features/demand/types";
import { useSuppliers, type Supplier } from "@/features/purchase/api";
import { ImageLightbox, type GalleryItem } from "@/features/orders/image-lightbox";
import { ProductThumb } from "@/features/purchase/ui";
import { api, errorMessage } from "@/lib/api/client";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

const REORDER_POINT_PDF_COLUMNS = [
  { key: "product_image", label: "Gambar Produk", section: "Variasi", align: "left", value: (_s: SKUDemandProfile) => "—" },
  { key: "parent_sku", label: "SKU Induk", section: "Produk Induk", align: "left", value: (s: SKUDemandProfile) => s.parent_sku || "—" },
  { key: "product_name", label: "Nama Produk", section: "Produk Induk", align: "left", value: (s: SKUDemandProfile) => s.product_name || "—" },
  { key: "supplier_product_link", label: "Link Produk", section: "Produk Induk", align: "left", value: (_s: SKUDemandProfile) => "—" },
  { key: "sku", label: "SKU Variasi", section: "Variasi", align: "left", value: (s: SKUDemandProfile) => s.sku || "—" },
  { key: "variant_name", label: "Nama Variasi", section: "Variasi", align: "left", value: (s: SKUDemandProfile) => s.variant_name?.trim() || "Default" },
  {
    key: "profit_priority",
    label: "Prioritas Profit",
    section: "Profit & Finance",
    align: "left",
    value: (s: SKUDemandProfile, en = false) => {
      const pr = PROFIT_PRIORITIES.find((p) => p.key === s.profit_priority);
      const pLabel = (en ? pr?.labelEn : pr?.label) || s.profit_priority || "";
      const parts = [
        pLabel,
        s.margin_pct != null ? `Margin ${formatPctID(s.margin_pct)}` : "",
        s.return_on_hpp_pct != null ? `Return on HPP ${formatPctID(s.return_on_hpp_pct)}` : "",
      ].filter(Boolean);
      return parts.length > 0 ? parts.join(" · ") : "—";
    },
  },
  { key: "profit_impact", label: "Dampak Profit", section: "Profit & Finance", align: "right", value: (s: SKUDemandProfile) => s.profit_impact == null ? "—" : fmtIDR(s.profit_impact) },
  { key: "margin_pct", label: "Margin (Finance)", section: "Profit & Finance", align: "right", value: (s: SKUDemandProfile) => formatPctID(s.margin_pct) },
  { key: "return_on_hpp_pct", label: "Return on HPP (Finance)", section: "Profit & Finance", align: "right", value: (s: SKUDemandProfile) => formatPctID(s.return_on_hpp_pct) },
  { key: "unit_cost", label: "HPP / Unit", section: "Profit & Finance", align: "right", value: (s: SKUDemandProfile) => s.unit_cost > 0 ? fmtIDR(s.unit_cost) : "—" },
  { key: "supplier", label: "Supplier", section: "Stok & Perencanaan", align: "left", value: (s: SKUDemandProfile) => s.supplier_name || "—" },
  { key: "warehouse", label: "Warehouse", section: "Stok & Perencanaan", align: "left", value: (s: SKUDemandProfile) => s.warehouse_name || "—" },
  { key: "available_stock", label: "Stok Tersedia", section: "Stok & Perencanaan", align: "right", value: (s: SKUDemandProfile) => `${s.available_stock.toLocaleString("id-ID")} unit` },
  { key: "on_hand_stock", label: "Stok Gudang", section: "Stok & Perencanaan", align: "right", value: (s: SKUDemandProfile) => `${s.on_hand_stock.toLocaleString("id-ID")} unit` },
  { key: "reserved_stock", label: "Stok Reserved", section: "Stok & Perencanaan", align: "right", value: (s: SKUDemandProfile) => `${s.reserved_stock.toLocaleString("id-ID")} unit` },
  { key: "incoming_stock", label: "PO Berjalan", section: "Stok & Perencanaan", align: "right", value: (s: SKUDemandProfile) => `${s.incoming_stock.toLocaleString("id-ID")} unit` },
  { key: "daily_demand", label: "Daily Demand", section: "Stok & Perencanaan", align: "right", value: (s: SKUDemandProfile, en = false) => `${s.forecast_daily_demand.toLocaleString("id-ID", { maximumFractionDigits: 2 })}${en ? "/day" : "/hari"}` },
  { key: "lead_time", label: "Lead Time", section: "Stok & Perencanaan", align: "right", value: (s: SKUDemandProfile, en = false) => `${s.supplier_lead_time_days} ${en ? "days" : "hari"}` },
  { key: "safety_stock", label: "Safety Stock", section: "Stok & Perencanaan", align: "right", value: (s: SKUDemandProfile) => `${s.recommended_safety_stock.toLocaleString("id-ID")} unit` },
  { key: "reorder_point", label: "Reorder Point", section: "Stok & Perencanaan", align: "right", value: (s: SKUDemandProfile) => `${s.calculated_reorder_point.toLocaleString("id-ID")} unit` },
  { key: "projected_inventory", label: "Projected Inv Pos", section: "Stok & Perencanaan", align: "right", value: (s: SKUDemandProfile) => `${s.projected_inventory_position.toLocaleString("id-ID")} unit` },
  { key: "replenishment", label: "Replenishment Qty", section: "Stok & Perencanaan", align: "right", value: (s: SKUDemandProfile, en = false) => isReplenishmentNeeded(s) ? `+${getDefaultReplenishmentQty(s).toLocaleString("id-ID")} unit` : coveredLabel(s, en) },
  { key: "required_date", label: "Required Order Date", section: "Stok & Perencanaan", align: "left", value: (s: SKUDemandProfile) => s.required_purchase_date || "—" },
] as const;

// English labels of the PDF columns and their sections (the Indonesian ones are on the columns).
const PDF_LABEL_EN: Record<string, string> = {
  product_image: "Product Image",
  parent_sku: "Parent SKU",
  product_name: "Product Name",
  supplier_product_link: "Product Link",
  sku: "Variant SKU",
  variant_name: "Variant Name",
  profit_priority: "Profit Priority",
  profit_impact: "Profit Impact",
  margin_pct: "Margin (Finance)",
  return_on_hpp_pct: "Return on COGS (Finance)",
  unit_cost: "COGS / Unit",
  supplier: "Supplier",
  warehouse: "Warehouse",
  available_stock: "Available Stock",
  on_hand_stock: "On-hand Stock",
  reserved_stock: "Reserved Stock",
  incoming_stock: "Open POs",
  daily_demand: "Daily Demand",
  lead_time: "Lead Time",
  safety_stock: "Safety Stock",
  reorder_point: "Reorder Point",
  projected_inventory: "Projected Inv Pos",
  replenishment: "Replenishment Qty",
  required_date: "Required Order Date",
};
const PDF_SECTION_EN: Record<string, string> = {
  "Produk Induk": "Parent Product",
  Variasi: "Variant",
  "Profit & Finance": "Profit & Finance",
  "Stok & Perencanaan": "Stock & Planning",
};
const pdfLabel = (c: { key: string; label: string }, en: boolean) => (en ? (PDF_LABEL_EN[c.key] ?? c.label) : c.label);
const pdfSection = (section: string, en: boolean) => (en ? (PDF_SECTION_EN[section] ?? section) : section);

const DEFAULT_REORDER_POINT_PDF_COLUMNS = [
  "parent_sku",
  "product_name",
  "supplier_product_link",
  "product_image",
  "sku",
  "variant_name",
  "replenishment",
];

type ReorderProductOption = {
  key: string;
  parentSKU: string;
  productName: string;
  imageURL?: string;
  variantIDs: string[];
  searchText: string;
};

function loadPDFImage(url?: string): Promise<string | null> {
  if (!url) return Promise.resolve(null);
  return new Promise((resolve) => {
    const image = new Image();
    image.crossOrigin = "anonymous";
    image.onload = () => {
      try {
        const canvas = document.createElement("canvas");
        canvas.width = image.naturalWidth;
        canvas.height = image.naturalHeight;
        const context = canvas.getContext("2d");
        if (!context) return resolve(null);
        context.fillStyle = "#FFFFFF";
        context.fillRect(0, 0, canvas.width, canvas.height);
        context.drawImage(image, 0, 0);
        resolve(canvas.toDataURL("image/jpeg", 0.85));
      } catch {
        resolve(null);
      }
    };
    image.onerror = () => resolve(null);
    image.src = url;
  });
}

function normalizePDFUrl(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) return "";
  return /^https?:\/\//i.test(trimmed) ? trimmed : `https://${trimmed}`;
}

function getSupplierProductLinks(sku: SKUDemandProfile, suppliers: Supplier[]): string[] {
  const parentSKU = sku.parent_sku?.trim().toLocaleLowerCase() || "";
  const skuKey = sku.sku.trim().toLocaleLowerCase();
  const byID = sku.supplier_id ? suppliers.filter((supplier) => supplier.id === sku.supplier_id) : [];
  const supplierNameKey = sku.supplier_name?.trim().toLocaleLowerCase() || "";
  const relevantSuppliers =
    byID.length > 0
      ? byID
      : supplierNameKey
        ? suppliers.filter((supplier) => supplier.name.trim().toLocaleLowerCase() === supplierNameKey)
        : [];
  const searchPool = relevantSuppliers.length > 0 ? relevantSuppliers : suppliers;

  const exact = searchPool
    .flatMap((supplier) => supplier.productLinkDetails ?? [])
    .filter((link) => {
      const k = link.parentSku?.trim().toLocaleLowerCase() || "";
      if (!k || !link.url?.trim()) return false;
      return (parentSKU && k === parentSKU) || k === skuKey || skuKey.startsWith(`${k}-`);
    })
    .map((link) => normalizePDFUrl(link.url))
    .filter(Boolean);
  if (exact.length > 0) return Array.from(new Set(exact));

  // Also check any supplier in case the parent SKU link was saved on another supplier record
  const anyExact = suppliers
    .flatMap((supplier) => supplier.productLinkDetails ?? [])
    .filter((link) => {
      const k = link.parentSku?.trim().toLocaleLowerCase() || "";
      if (!k || !link.url?.trim()) return false;
      return (parentSKU && k === parentSKU) || k === skuKey || skuKey.startsWith(`${k}-`);
    })
    .map((link) => normalizePDFUrl(link.url))
    .filter(Boolean);
  if (anyExact.length > 0) return Array.from(new Set(anyExact));

  if (relevantSuppliers.length > 0) {
    const unmapped = relevantSuppliers
      .flatMap((supplier) => supplier.productLinkDetails ?? [])
      .filter((link) => !link.parentSku?.trim() && link.url?.trim())
      .map((link) => normalizePDFUrl(link.url))
      .filter(Boolean);
    if (unmapped.length > 0) return Array.from(new Set(unmapped));
  }
  return [];
}

/** "1 Feb" style date for an ETA (YYYY-MM-DD); "" when absent or invalid. */
function formatEtaShort(eta?: string, en = false) {
  if (!eta) return "";
  const d = new Date(`${eta}T00:00:00`);
  if (Number.isNaN(d.getTime())) return "";
  return d.toLocaleDateString(en ? "en-GB" : "id-ID", { day: "numeric", month: "short" });
}

/**
 * Label when no new order is needed. Out of stock but covered by open POs reads
 * "Menunggu PO +60 · ETA 1 Feb" instead of "Cukup", so an empty shelf is not
 * mistaken for a healthy one.
 */
function coveredLabel(sku: SKUDemandProfile, en = false) {
  if (sku.available_stock <= 0 && sku.incoming_stock > 0) {
    const eta = formatEtaShort(sku.incoming_eta, en);
    return `${en ? "Awaiting PO" : "Menunggu PO"} +${sku.incoming_stock.toLocaleString("id-ID")}${eta ? ` · ETA ${eta}` : ""}`;
  }
  return en ? "Sufficient" : "Cukup";
}

function isReplenishmentNeeded(sku: SKUDemandProfile) {
  return sku.replenishment_needed || (sku.available_stock <= 0 && sku.incoming_stock <= 0);
}

function getDefaultReplenishmentQty(sku: SKUDemandProfile) {
  if (!isReplenishmentNeeded(sku)) return 0;
  let qty = sku.recommended_order_qty;
  if (qty <= 0) qty = Math.max(0, sku.predicted_units + sku.recommended_safety_stock - sku.available_stock - sku.incoming_stock);
  if (qty <= 0 && sku.incoming_stock <= 0) qty = Math.max(10, sku.recommended_safety_stock);
  return qty;
}

function getBudgetInitialQty(sku: SKUDemandProfile) {
  return sku.available_stock <= 0 ? 1 : getDefaultReplenishmentQty(sku);
}

function getBudgetMaximumReplenishmentQty(sku: SKUDemandProfile) {
  if (sku.available_stock <= 0) {
    return Math.max(
      getDefaultReplenishmentQty(sku),
      10,
      sku.predicted_units + sku.recommended_safety_stock - sku.incoming_stock,
    );
  }
  return getDefaultReplenishmentQty(sku);
}

function getBudgetSliderMaximumQty(sku: SKUDemandProfile) {
  const recommendedQty = getBudgetMaximumReplenishmentQty(sku);
  return Math.max(recommendedQty, recommendedQty * 2 - 1);
}

function getStockoutSliderQty(sku: SKUDemandProfile, percent: number) {
  const initialQty = getBudgetInitialQty(sku);
  const maximumQty = getBudgetSliderMaximumQty(sku);
  if (percent <= 0 || maximumQty <= initialQty) return initialQty;
  const increase = Math.max(1, Math.ceil((maximumQty - initialQty) * (percent / 100)));
  return Math.min(maximumQty, initialQty + increase);
}

function truncateReportText(value: string, maxLength = 40) {
  const text = value.trim();
  if (text.length <= maxLength) return text;
  return `${text.slice(0, maxLength - 3).trimEnd()}...`;
}

function getBudgetAdjustedQuantities(skus: SKUDemandProfile[], budget: number, budgetPercent: number) {
  const minTotal = skus.reduce((sum, sku) => sum + Math.max(0, sku.unit_cost), 0);
  const recommendedTotal = skus.reduce((sum, sku) => sum + getDefaultReplenishmentQty(sku) * Math.max(0, sku.unit_cost), 0);
  const maxTotal = skus.reduce((sum, sku) => sum + getBudgetSliderMaximumQty(sku) * Math.max(0, sku.unit_cost), 0);
  const ratio = budgetPercent <= 100
    ? recommendedTotal <= minTotal
      ? Math.min(1, Math.max(0, budgetPercent / 100))
      : Math.min(1, Math.max(0, (budget - minTotal) / (recommendedTotal - minTotal)))
    : maxTotal <= recommendedTotal
      ? Math.min(1, Math.max(0, (budgetPercent - 100) / 100))
      : Math.min(1, Math.max(0, (budget - recommendedTotal) / (maxTotal - recommendedTotal)));

  return Object.fromEntries(skus.map((sku) => {
    const defaultQty = getDefaultReplenishmentQty(sku);
    const maxQty = getBudgetSliderMaximumQty(sku);
    const qty = budgetPercent <= 100
      ? Math.max(1, 1 + Math.floor((defaultQty - 1) * ratio))
      : Math.max(defaultQty, defaultQty + Math.floor((maxQty - defaultQty) * ratio));
    return [sku.variant_id, Math.min(maxQty, qty)];
  }));
}

function getPDFColumnMenuPosition(anchor: HTMLElement) {
  const rect = anchor.getBoundingClientRect();
  const width = Math.min(340, window.innerWidth - 24);
  const left = Math.max(12, Math.min(rect.right - width, window.innerWidth - width - 12));
  const top = Math.min(rect.bottom + 8, Math.max(12, window.innerHeight - 220));
  const maxHeight = Math.max(180, Math.min(window.innerHeight * 0.75, window.innerHeight - top - 16));
  return { top, left, width, maxHeight };
}

// ============================================================================
// Section 8: Stock Coverage
// ============================================================================
type TFn = (id: string, en: string, vars?: Record<string, string | number>) => string;

/** Display label of a stock coverage status code (the code itself stays the filter value). */
function coverageStatusLabel(status: string, t: TFn): string {
  switch (status) {
    case "ALL":
      return t("Semua", "All");
    case "OUT_OF_STOCK":
      return t("Habis", "Out of stock");
    case "CRITICAL":
      return t("Kritis", "Critical");
    case "LOW":
      return t("Menipis", "Low");
    case "HEALTHY":
      return t("Sehat", "Healthy");
    case "EXCESS_STOCK":
      return t("Berlebih", "Excess stock");
    default:
      return status.replaceAll("_", " ");
  }
}

/** Display label of a stockout risk code. */
function stockoutRiskLabel(risk: string, t: TFn): string {
  switch (risk) {
    case "ALL":
      return t("Semua", "All");
    case "CRITICAL":
      return t("Kritis", "Critical");
    case "HIGH":
      return t("Tinggi", "High");
    case "MEDIUM":
      return t("Sedang", "Medium");
    case "LOW":
      return t("Rendah", "Low");
    default:
      return risk.replaceAll("_", " ");
  }
}

/** Display label of a recommended action code from the demand report. */
function recommendedActionLabel(action: string, t: TFn): string {
  switch (action) {
    case "SEND_TO_PROVIO_PROCURE":
      return t("Kirim ke PROViO Procure", "Send to PROViO Procure");
    case "CREATE_REPLENISHMENT_RECOMMENDATION":
      return t("Buat rekomendasi restock", "Create a replenishment recommendation");
    case "REVIEW_INCOMING_STOCK":
      return t("Cek stok dalam perjalanan", "Review incoming stock");
    case "NOTIFY_INVENTORY_MANAGER":
      return t("Beri tahu manajer stok", "Notify the inventory manager");
    case "REVIEW_STOCK":
      return t("Tinjau stok", "Review stock");
    default:
      return action.replaceAll("_", " ");
  }
}

function StockCoverageBody() {
  const { report, isDark, openSKUDrawer } = useDemandEngine();
  const { t, locale } = useLocale();
  const num = (n: number) => n.toLocaleString(locale === "en" ? "en-US" : "id-ID");
  const [statusFilter, setStatusFilter] = useState("ALL");
  const [page, setPage] = useState(1);
  const pageSize = 20;

  if (!report) return null;
  const filtered = (report.skus ?? [])
    .filter((s) => statusFilter === "ALL" || s.coverage_status === statusFilter)
    .sort((a, b) => a.stock_coverage_days - b.stock_coverage_days);

  return (
    <div className="space-y-4">
      <div className="-mx-3.5 flex gap-1.5 overflow-x-auto px-3.5 [scrollbar-width:none] sm:mx-0 sm:flex-wrap sm:px-0 [&::-webkit-scrollbar]:hidden">
        {["ALL", "OUT_OF_STOCK", "CRITICAL", "LOW", "HEALTHY", "EXCESS_STOCK"].map((st) => (
          <button
            key={st}
            type="button"
            onClick={() => {
              setPage(1);
              setStatusFilter(st);
            }}
            className={cn(
              "shrink-0 rounded-xl border px-3 py-2 text-xs font-semibold whitespace-nowrap transition sm:py-1.5",
              statusFilter === st
                ? "border-[#007AFF] bg-[#007AFF] text-white"
                : isDark
                  ? "border-slate-800 bg-slate-900 text-slate-300"
                  : "border-slate-200 bg-white text-slate-600",
            )}
          >
            {coverageStatusLabel(st, t)}
          </button>
        ))}
      </div>

      <div
        className={cn(
          "overflow-hidden rounded-2xl border",
          isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
        )}
      >
        <div className="border-b px-4 py-3" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
          <h3 className="text-sm font-bold">
            {t("Analisis Cakupan Stok (Stok Tersedia ÷ Prediksi Harian)", "Stock Coverage Analysis (Available Stock ÷ Daily Forecast)")}
          </h3>
          <p className="text-xs text-slate-500">
            <strong>{t("Stok dalam perjalanan belum dihitung sebagai stok tersedia", "Incoming stock is not counted as available")}</strong>{" "}
            {t(
              "sampai penerimaan barang dikonfirmasi di gudang.",
              "until the goods receipt is confirmed at the warehouse.",
            )}
          </p>
        </div>
        <div className="stack-table overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead
              className={cn(
                "border-b text-[11px] uppercase",
                isDark ? "border-slate-800 bg-slate-950/60 text-slate-400" : "border-slate-200 bg-slate-50 text-slate-500",
              )}
            >
              <tr>
                <th className="px-3.5 py-2.5">{t("SKU & Gudang", "SKU & Warehouse")}</th>
                <th className="px-3 py-2.5 text-right">{t("Stok Tersedia", "Available Stock")}</th>
                <th className="px-3 py-2.5 text-right">{t("Dipesan / Rusak", "Reserved / Damaged")}</th>
                <th className="px-3 py-2.5 text-right">{t("PO Masuk", "Incoming PO")}</th>
                <th className="px-3 py-2.5 text-right">{t("Prediksi/Hari", "Forecast/Day")}</th>
                <th className="px-3 py-2.5 text-right">{t("Cakupan Stok", "Stock Coverage")}</th>
                <th className="px-3 py-2.5 text-right">{t("Sisa Proyeksi ({h} hari)", "Projected Balance ({h} days)", { h: report.horizon_days })}</th>
                <th className="px-3.5 py-2.5">Status</th>
              </tr>
            </thead>
            <tbody className="divide-y" style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
              {filtered.slice((page - 1) * pageSize, page * pageSize).map((s) => (
                <tr
                  key={s.variant_id}
                  onClick={() => openSKUDrawer(s)}
                  className={cn("cursor-pointer", isDark ? "hover:bg-slate-800/40" : "hover:bg-blue-50/40")}
                >
                  <td className="max-w-[250px] px-3.5 py-2.5">
                    <p className="font-mono font-bold text-[#007AFF]">{s.sku}</p>
                    <p className="truncate text-[11px] text-slate-500">
                      {s.product_name} · {s.warehouse_name}
                    </p>
                  </td>
                  <td className="px-3 py-2.5 text-right font-bold tabular-nums">{num(s.available_stock)}</td>
                  <td className="px-3 py-2.5 text-right text-slate-500 tabular-nums">
                    {num(s.reserved_stock)} / {num(s.damaged_stock + s.quarantined_stock)}
                  </td>
                  <td className="px-3 py-2.5 text-right font-semibold text-emerald-600 tabular-nums">
                    {num(s.incoming_stock)}
                  </td>
                  <td className="px-3 py-2.5 text-right tabular-nums">{t("{v}/hari", "{v}/day", { v: s.forecast_daily_demand.toFixed(2) })}</td>
                  <td className="px-3 py-2.5 text-right font-bold tabular-nums">{t("{n} hari", "{n} days", { n: s.stock_coverage_days.toFixed(1) })}</td>
                  <td
                    className={cn(
                      "px-3 py-2.5 text-right font-bold tabular-nums",
                      s.projected_balance < 0 ? "text-rose-600" : "text-emerald-600",
                    )}
                  >
                    {t("{n} unit", "{n} units", { n: num(s.projected_balance) })}
                  </td>
                  <td className="px-3.5 py-2.5">
                    <span
                      className={cn(
                        "rounded-full px-2 py-0.5 text-[10.5px] font-bold",
                        s.coverage_status === "OUT_OF_STOCK" || s.coverage_status === "CRITICAL"
                          ? "bg-rose-500/15 text-rose-600"
                          : s.coverage_status === "LOW"
                            ? "bg-amber-500/15 text-amber-600"
                            : s.coverage_status === "EXCESS_STOCK"
                              ? "bg-indigo-500/15 text-indigo-600"
                              : "bg-emerald-500/15 text-emerald-600",
                      )}
                    >
                      {coverageStatusLabel(s.coverage_status, t)}
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <PaginationFooter
          page={page}
          totalItems={filtered.length}
          pageSize={pageSize}
          onPageChange={setPage}
          isDark={isDark}
        />
      </div>
    </div>
  );
}

// ============================================================================
// Section 9: Stockout Prediction
// ============================================================================
function StockoutPredictionBody() {
  const { report, isDark, openSKUDrawer } = useDemandEngine();
  const { t, locale } = useLocale();
  const num = (n: number) => n.toLocaleString(locale === "en" ? "en-US" : "id-ID");
  const [riskFilter, setRiskFilter] = useState("ALL");
  const [page, setPage] = useState(1);
  const pageSize = 20;

  if (!report) return null;
  const skus = (report.skus ?? [])
    .filter((s) => s.forecast_daily_demand > 0 || s.available_stock === 0)
    .filter((s) => riskFilter === "ALL" || s.stockout_risk === riskFilter)
    .sort((a, b) => a.stock_coverage_days - b.stock_coverage_days);

  const critCnt = (report.skus ?? []).filter((s) => s.stockout_risk === "CRITICAL").length;
  const highCnt = (report.skus ?? []).filter((s) => s.stockout_risk === "HIGH").length;
  const medCnt = (report.skus ?? []).filter((s) => s.stockout_risk === "MEDIUM").length;

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-3 gap-2 sm:gap-3">
        <div className={cn("min-w-0 rounded-2xl border p-3 sm:p-4", isDark ? "border-slate-800 bg-slate-900" : "border-rose-200 bg-rose-50/50")}>
          <p className="text-[10.5px] leading-tight font-semibold sm:text-xs text-rose-600">
            {t("Kritis (habis 0–{d} hari)", "Critical (out in 0–{d} days)", { d: report.settings.stockout_critical_days })}
          </p>
          <p className="mt-1 text-lg font-bold sm:text-2xl text-rose-600">{num(critCnt)} SKU</p>
        </div>
        <div className={cn("min-w-0 rounded-2xl border p-3 sm:p-4", isDark ? "border-slate-800 bg-slate-900" : "border-amber-200 bg-amber-50/50")}>
          <p className="text-[10.5px] leading-tight font-semibold sm:text-xs text-amber-600">
            {t("Tinggi ({a}–{b} hari)", "High ({a}–{b} days)", {
              a: report.settings.stockout_critical_days + 1,
              b: report.settings.stockout_high_days,
            })}
          </p>
          <p className="mt-1 text-lg font-bold sm:text-2xl text-amber-600">{num(highCnt)} SKU</p>
        </div>
        <div className={cn("min-w-0 rounded-2xl border p-3 sm:p-4", isDark ? "border-slate-800 bg-slate-900" : "border-blue-200 bg-blue-50/50")}>
          <p className="text-[10.5px] leading-tight font-semibold sm:text-xs text-[#007AFF]">
            {t("Sedang ({a}–{b} hari)", "Medium ({a}–{b} days)", {
              a: report.settings.stockout_high_days + 1,
              b: report.settings.stockout_medium_days,
            })}
          </p>
          <p className="mt-1 text-lg font-bold sm:text-2xl text-[#007AFF]">{num(medCnt)} SKU</p>
        </div>
      </div>

      <div className="-mx-3.5 flex gap-1.5 overflow-x-auto px-3.5 [scrollbar-width:none] sm:mx-0 sm:flex-wrap sm:px-0 [&::-webkit-scrollbar]:hidden">
        {["ALL", "CRITICAL", "HIGH", "MEDIUM", "LOW"].map((rk) => (
          <button
            key={rk}
            type="button"
            onClick={() => {
              setPage(1);
              setRiskFilter(rk);
            }}
            className={cn(
              "shrink-0 rounded-xl border px-3 py-2 text-xs font-semibold sm:py-1.5",
              riskFilter === rk ? "border-[#007AFF] bg-[#007AFF] text-white" : "border-slate-200 bg-white text-slate-600 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-300",
            )}
          >
            {rk === "ALL" ? t("Semua risiko", "All risks") : t("Risiko: {r}", "Risk: {r}", { r: stockoutRiskLabel(rk, t) })}
          </button>
        ))}
      </div>

      <div
        className={cn(
          "overflow-hidden rounded-2xl border",
          isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
        )}
      >
        <div className="stack-table overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead
              className={cn(
                "sticky top-0 z-10 border-b text-[10px] uppercase tracking-wide",
                isDark ? "border-slate-800 bg-slate-950/60 text-slate-400" : "border-slate-200 bg-slate-50 text-slate-500",
              )}
            >
              <tr>
                <th className="px-3.5 py-2.5">{t("SKU & Produk", "SKU & Product")}</th>
                <th className="px-3 py-2.5">{t("Toko & Gudang", "Store & Warehouse")}</th>
                <th className="px-3 py-2.5 text-right">{t("Tersedia", "Available")}</th>
                <th className="px-3 py-2.5 text-right">{t("Permintaan/Hari", "Daily Demand")}</th>
                <th className="px-3 py-2.5 text-right">{t("Cakupan", "Coverage")}</th>
                <th className="px-3 py-2.5">{t("Perkiraan Habis", "Est. Stockout Date")}</th>
                <th className="px-3 py-2.5">{t("Risiko", "Risk Level")}</th>
                <th className="px-3.5 py-2.5">{t("Rekomendasi", "Recommended Action")}</th>
              </tr>
            </thead>
            <tbody className="divide-y" style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
              {skus.slice((page - 1) * pageSize, page * pageSize).map((s) => (
                <tr
                  key={s.variant_id}
                  onClick={() => openSKUDrawer(s)}
                  className={cn("cursor-pointer", isDark ? "hover:bg-slate-800/40" : "hover:bg-blue-50/40")}
                >
                  <td className="max-w-[240px] px-3.5 py-2.5">
                    <p className="font-mono font-bold text-[#007AFF]">{s.sku}</p>
                    <p className="truncate text-[11px] text-slate-500">{s.product_name}</p>
                  </td>
                  <td className="px-3 py-2.5 text-slate-500">
                    {s.store_name} · {s.warehouse_name}
                  </td>
                  <td className="px-3 py-2.5 text-right font-bold tabular-nums">{num(s.available_stock)}</td>
                  <td className="px-3 py-2.5 text-right tabular-nums">{t("{v}/hari", "{v}/day", { v: s.forecast_daily_demand.toFixed(2) })}</td>
                  <td className="px-3 py-2.5 text-right font-semibold tabular-nums">{t("{n} hari", "{n} days", { n: s.stock_coverage_days.toFixed(1) })}</td>
                  <td className="px-3 py-2.5 font-mono font-semibold">
                    {s.estimated_stockout_date
                      ? new Date(`${s.estimated_stockout_date}T00:00:00`).toLocaleDateString(locale === "en" ? "en-GB" : "id-ID", {
                          day: "numeric",
                          month: "short",
                          year: "numeric",
                        })
                      : t("> 90 hari", "> 90 days")}
                  </td>
                  <td className="px-3 py-2.5">
                    <span
                      className={cn(
                        "rounded-full px-2 py-0.5 text-[10.5px] font-bold",
                        s.stockout_risk === "CRITICAL"
                          ? "bg-rose-500/15 text-rose-600"
                          : s.stockout_risk === "HIGH"
                            ? "bg-amber-500/15 text-amber-600"
                            : s.stockout_risk === "MEDIUM"
                              ? "bg-blue-500/15 text-[#007AFF]"
                              : "bg-emerald-500/15 text-emerald-600",
                      )}
                    >
                      {stockoutRiskLabel(s.stockout_risk, t)}
                    </span>
                  </td>
                  <td className="px-3.5 py-2.5 font-semibold text-[#007AFF]">
                    {recommendedActionLabel(s.recommended_action, t)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <PaginationFooter
          page={page}
          totalItems={skus.length}
          pageSize={pageSize}
          onPageChange={setPage}
          isDark={isDark}
        />
      </div>
    </div>
  );
}

// ============================================================================
// Section 10: Reorder Point & PROViO Procure Handoff
// ============================================================================
function ReorderPointBody() {
  const { report, isDark, filter, openSKUDrawer } = useDemandEngine();
  const { t, locale } = useLocale();
  const en = locale === "en";
  const queryClient = useQueryClient();
  const [selectedIDs, setSelectedIDs] = useState<string[]>([]);
  const [filteredProductKeys, setFilteredProductKeys] = useState<string[]>([]);
  const [productSearchQuery, setProductSearchQuery] = useState("");
  const [productPickerOpen, setProductPickerOpen] = useState(false);
  const productPickerRef = useRef<HTMLDivElement>(null);
  const [onlyNeedsReplenishment, setOnlyNeedsReplenishment] = useState(false);
  const [banner, setBanner] = useState<string | null>(null);
  const [page, setPage] = useState(1);
  const [priority, setPriority] = useState<ProfitPriority>("");
  const [supplierFilter, setSupplierFilter] = useState<string>("");
  const [supplierSearchQuery, setSupplierSearchQuery] = useState("");
  const [supplierPickerOpen, setSupplierPickerOpen] = useState(false);
  const supplierPickerRef = useRef<HTMLDivElement>(null);
  const [pdfColumns, setPdfColumns] = useState<string[]>(() => [...DEFAULT_REORDER_POINT_PDF_COLUMNS]);
  const suppliersQuery = useSuppliers();
  const suppliers = suppliersQuery.data ?? [];
  const [pdfColumnMenuOpen, setPdfColumnMenuOpen] = useState(false);
  const [pdfColumnMenuPosition, setPdfColumnMenuPosition] = useState<{ top: number; left: number; width: number; maxHeight: number } | null>(null);
  const pdfColumnButtonRef = useRef<HTMLButtonElement>(null);
  const pdfColumnMenuRef = useRef<HTMLDivElement>(null);
  const [isExportingPdf, setIsExportingPdf] = useState(false);
  const [pdfError, setPdfError] = useState<string | null>(null);
  const [budgetDialogOpen, setBudgetDialogOpen] = useState(false);
  // Photo preview inside the budget dialog: index into budgetGallery.
  const [budgetImageIndex, setBudgetImageIndex] = useState<number | null>(null);
  const [salesDetailSku, setSalesDetailSku] = useState<SKUDemandProfile | null>(null);
  const [salesTxItems, setSalesTxItems] = useState<
    {
      order_id: string;
      external_order_sn: string;
      order_date: string;
      order_status: string;
      store_name: string;
      quantity: number;
      unit_price: number;
      line_total: number;
    }[]
  >([]);
  const [salesTxLoading, setSalesTxLoading] = useState(false);

  useEffect(() => {
    if (!salesDetailSku) {
      setSalesTxItems([]);
      return;
    }
    let alive = true;
    setSalesTxLoading(true);
    api<{
      items: {
        order_id: string;
        external_order_sn: string;
        order_date: string;
        order_status: string;
        store_name: string;
        quantity: number;
        unit_price: number;
        line_total: number;
      }[];
    }>("/demand/sku-transactions", {
      query: {
        variant_id: salesDetailSku.variant_id,
        sku: salesDetailSku.sku,
        days: salesDetailSku.period_days || filter.days,
      },
    })
      .then((res) => {
        if (alive) setSalesTxItems(Array.isArray(res?.items) ? res.items : []);
      })
      .catch(() => {
        if (alive) setSalesTxItems([]);
      })
      .finally(() => {
        if (alive) setSalesTxLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [salesDetailSku, filter.days]);
  const [budgetPercent, setBudgetPercent] = useState(100);
  const [stockoutQtyPercent, setStockoutQtyPercent] = useState(0);
  const [quantityOverrides, setQuantityOverrides] = useState<Record<string, number>>({});
  const pageSize = 20;

  useEffect(() => {
    if (!pdfColumnMenuOpen) return;
    const updatePosition = () => {
      if (pdfColumnButtonRef.current) setPdfColumnMenuPosition(getPDFColumnMenuPosition(pdfColumnButtonRef.current));
    };
    const closeOnOutsidePointer = (event: PointerEvent) => {
      const target = event.target as Node;
      if (!pdfColumnMenuRef.current?.contains(target) && !pdfColumnButtonRef.current?.contains(target)) {
        setPdfColumnMenuOpen(false);
      }
    };
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === "Escape") setPdfColumnMenuOpen(false);
    };
    document.addEventListener("pointerdown", closeOnOutsidePointer);
    document.addEventListener("keydown", closeOnEscape);
    window.addEventListener("resize", updatePosition);
    window.addEventListener("scroll", updatePosition, true);
    return () => {
      document.removeEventListener("pointerdown", closeOnOutsidePointer);
      document.removeEventListener("keydown", closeOnEscape);
      window.removeEventListener("resize", updatePosition);
      window.removeEventListener("scroll", updatePosition, true);
    };
  }, [pdfColumnMenuOpen]);

  useEffect(() => {
    if (selectedIDs.length > 0) setPdfError(null);
  }, [selectedIDs]);

  useEffect(() => {
    if (!productPickerOpen) return;
    const closeOnOutsidePointer = (event: PointerEvent) => {
      if (!productPickerRef.current?.contains(event.target as Node)) setProductPickerOpen(false);
    };
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === "Escape") setProductPickerOpen(false);
    };
    document.addEventListener("pointerdown", closeOnOutsidePointer);
    document.addEventListener("keydown", closeOnEscape);
    return () => {
      document.removeEventListener("pointerdown", closeOnOutsidePointer);
      document.removeEventListener("keydown", closeOnEscape);
    };
  }, [productPickerOpen]);

  useEffect(() => {
    if (!supplierPickerOpen) return;
    const closeOnOutsidePointer = (event: PointerEvent) => {
      if (!supplierPickerRef.current?.contains(event.target as Node)) setSupplierPickerOpen(false);
    };
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === "Escape") setSupplierPickerOpen(false);
    };
    document.addEventListener("pointerdown", closeOnOutsidePointer);
    document.addEventListener("keydown", closeOnEscape);
    return () => {
      document.removeEventListener("pointerdown", closeOnOutsidePointer);
      document.removeEventListener("keydown", closeOnEscape);
    };
  }, [supplierPickerOpen]);

  const sendBulkMut = useMutation({
    mutationFn: ({ ids, quantities }: { ids: string[]; quantities: Record<string, number> }) =>
      api("/demand/replenishments/send", {
        method: "POST",
        body: {
          variant_ids: ids,
          variant_quantities: quantities,
          period_days: filter.days,
          horizon_days: filter.horizonDays,
          notes: "Batch Replenishment Recommendation dari Reorder Point Engine (tanpa auto-PO).",
        },
      }),
    onSuccess: (_res, { ids }) => {
      setSelectedIDs([]);
      setFilteredProductKeys([]);
      setBudgetDialogOpen(false);
      setBanner(
        t("{n} rekomendasi Replenishment berhasil dikirim ke antrean PROViO Procure.", "{n} replenishment recommendations sent to the PROViO Procure queue.", {
          n: ids.length.toLocaleString("id-ID"),
        }),
      );
      queryClient.invalidateQueries({ queryKey: ["PROVIO-demand-report"] });
      queryClient.invalidateQueries({ queryKey: ["procure-demand-replenishments"] });
    },
    onError: (err) => setBanner(errorMessage(err)),
  });

  const allSortedSkus = useMemo(
    () =>
      // Needed first, the largest profit impact on top.
      [...(report?.skus ?? [])].sort(
        (a, b) =>
          Number(isReplenishmentNeeded(b)) - Number(isReplenishmentNeeded(a)) ||
          (b.profit_impact ?? -1) - (a.profit_impact ?? -1),
      ),
    [report?.skus],
  );

  const productOptions = useMemo(() => {
    const groups = new Map<string, ReorderProductOption>();
    for (const sku of allSortedSkus) {
      const parentSKU = sku.parent_sku?.trim() || "";
      const key = parentSKU ? `parent:${parentSKU.toLocaleLowerCase()}` : `variant:${sku.variant_id}`;
      const group = groups.get(key) ?? {
        key,
        parentSKU: parentSKU || "—",
        productName: sku.product_name || t("Produk tanpa nama", "Unnamed product"),
        imageURL: sku.image_url,
        variantIDs: [],
        searchText: "",
      };
      group.variantIDs.push(sku.variant_id);
      group.imageURL ||= sku.image_url;
      group.searchText += ` ${sku.sku} ${sku.parent_sku ?? ""} ${sku.product_name} ${sku.variant_name}`;
      groups.set(key, group);
    }
    return Array.from(groups.values());
  }, [allSortedSkus, t]);

  const filteredProductKeySet = useMemo(() => new Set(filteredProductKeys), [filteredProductKeys]);
  const filteredVariantIDSet = useMemo(() => {
    if (filteredProductKeys.length === 0) return null;
    const ids = new Set<string>();
    for (const opt of productOptions) {
      if (filteredProductKeySet.has(opt.key)) {
        for (const vid of opt.variantIDs) ids.add(vid);
      }
    }
    return ids;
  }, [filteredProductKeys.length, filteredProductKeySet, productOptions]);

  const supplierFilterOptions = useMemo(() => {
    const map = new Map<string, { key: string; label: string; count: number; images: string[] }>();
    let unassignedCount = 0;
    const unassignedImages: string[] = [];
    for (const s of allSortedSkus) {
      const name = s.supplier_name?.trim() || "";
      const key = s.supplier_id || name.toLocaleLowerCase();
      if (!key) {
        unassignedCount++;
        if (s.image_url && unassignedImages.length < 3 && !unassignedImages.includes(s.image_url)) {
          unassignedImages.push(s.image_url);
        }
        continue;
      }
      const existing = map.get(key);
      if (existing) {
        existing.count++;
        if (s.image_url && existing.images.length < 3 && !existing.images.includes(s.image_url)) {
          existing.images.push(s.image_url);
        }
      } else {
        map.set(key, {
          key,
          label: name || s.supplier_id || "Supplier",
          count: 1,
          images: s.image_url ? [s.image_url] : [],
        });
      }
    }
    const sorted = Array.from(map.values()).sort((a, b) => a.label.localeCompare(b.label, "id-ID"));
    return { items: sorted, unassignedCount, unassignedImages };
  }, [allSortedSkus]);

  const matchingSupplierOptions = useMemo(() => {
    const q = supplierSearchQuery.trim().toLocaleLowerCase();
    if (!q) return supplierFilterOptions.items;
    return supplierFilterOptions.items.filter((opt) => opt.label.toLocaleLowerCase().includes(q));
  }, [supplierFilterOptions.items, supplierSearchQuery]);

  const activeSupplierOption = useMemo(() => {
    if (!supplierFilter) return null;
    if (supplierFilter === "__UNASSIGNED__") {
      return {
        key: "__UNASSIGNED__",
        label: t("Tanpa Supplier", "No supplier"),
        count: supplierFilterOptions.unassignedCount,
        images: supplierFilterOptions.unassignedImages,
      };
    }
    return supplierFilterOptions.items.find((opt) => opt.key === supplierFilter) ?? null;
  }, [supplierFilter, supplierFilterOptions, t]);

  const skus = useMemo(
    () =>
      allSortedSkus.filter((s) => {
        if (filteredVariantIDSet && !filteredVariantIDSet.has(s.variant_id)) return false;
        if (onlyNeedsReplenishment && !isReplenishmentNeeded(s)) return false;
        if (priority && s.profit_priority !== priority) return false;
        if (supplierFilter) {
          const key = s.supplier_id || s.supplier_name?.trim().toLocaleLowerCase() || "";
          if (supplierFilter === "__UNASSIGNED__") {
            if (key !== "") return false;
          } else if (key !== supplierFilter) {
            return false;
          }
        }
        return true;
      }),
    [allSortedSkus, filteredVariantIDSet, onlyNeedsReplenishment, priority, supplierFilter],
  );
  const supplierProductLinkGroups = useMemo(() => {
    const groups = new Map<string, { ownerVariantID: string; urls: string[] }>();
    for (const sku of skus) {
      const parentKey = sku.parent_sku?.trim().toLocaleLowerCase();
      if (!parentKey) continue;
      const group = groups.get(parentKey) ?? { ownerVariantID: sku.variant_id, urls: [] };
      group.urls = Array.from(new Set([...group.urls, ...getSupplierProductLinks(sku, suppliers)]));
      groups.set(parentKey, group);
    }
    return groups;
  }, [skus, suppliers]);

  const priorityStats = useMemo(() => {
    const m = new Map<string, { ids: string[]; impact: number }>();
    for (const s of allSortedSkus) {
      if (!s.profit_priority) continue;
      const v = m.get(s.profit_priority) ?? { ids: [], impact: 0 };
      v.ids.push(s.variant_id);
      v.impact += s.profit_impact ?? 0;
      m.set(s.profit_priority, v);
    }
    return m;
  }, [allSortedSkus]);
  const highIDs = priorityStats.get("HIGH")?.ids ?? [];

  const needReplenishmentIDs = useMemo(
    () => allSortedSkus.filter(isReplenishmentNeeded).map((s) => s.variant_id),
    [allSortedSkus],
  );
  const outOfStockCount = allSortedSkus.filter((sku) => sku.available_stock <= 0).length;

  const visibleSkus = useMemo(
    () => skus.slice((page - 1) * pageSize, page * pageSize),
    [skus, page, pageSize],
  );
  const visibleLinkOwnerIDs = useMemo(() => {
    const parentKeys = new Set<string>();
    const ownerIDs = new Set<string>();
    for (const sku of visibleSkus) {
      const parentKey = sku.parent_sku?.trim().toLocaleLowerCase();
      if (!parentKey || parentKeys.has(parentKey)) continue;
      parentKeys.add(parentKey);
      ownerIDs.add(sku.variant_id);
    }
    return ownerIDs;
  }, [visibleSkus]);

  const selectedSet = useMemo(() => new Set(selectedIDs), [selectedIDs]);

  const matchingProductOptions = useMemo(() => {
    const query = productSearchQuery.trim().toLocaleLowerCase();
    const matches = query
      ? productOptions.filter((option) => option.searchText.toLocaleLowerCase().includes(query))
      : productOptions;
    return matches.slice(0, 10);
  }, [productOptions, productSearchQuery]);

  const selectedProductOptions = useMemo(
    () => productOptions
      .filter((option) => filteredProductKeySet.has(option.key))
      .map((option) => ({ ...option, selectedCount: option.variantIDs.filter((id) => selectedSet.has(id)).length })),
    [productOptions, filteredProductKeySet, selectedSet],
  );

  const allVisibleSelected =
    visibleSkus.length > 0 && visibleSkus.every((s) => selectedSet.has(s.variant_id));
  const someVisibleSelected = visibleSkus.some((s) => selectedSet.has(s.variant_id));
  const allFilteredSelected =
    skus.length > 0 && skus.every((s) => selectedSet.has(s.variant_id));
  const selectedSkus = useMemo(
    () => allSortedSkus.filter((s) => selectedSet.has(s.variant_id)),
    [allSortedSkus, selectedSet],
  );
  const selectedOutOfStockSkus = useMemo(
    () => selectedSkus.filter((sku) => sku.available_stock <= 0),
    [selectedSkus],
  );
  const selectedOutOfStockQtyOneSkus = useMemo(
    () => selectedOutOfStockSkus.filter((sku) => getDefaultReplenishmentQty(sku) <= 1),
    [selectedOutOfStockSkus],
  );
  const estimatedSelectedHPP = useMemo(
    () => selectedSkus.reduce((total, sku) => total + getDefaultReplenishmentQty(sku) * Math.max(0, sku.unit_cost), 0),
    [selectedSkus],
  );
  const minimumBudget = useMemo(
    () => selectedSkus.reduce((total, sku) => total + Math.max(0, sku.unit_cost), 0),
    [selectedSkus],
  );
  const budgetMaximum = Math.max(estimatedSelectedHPP, minimumBudget);
  const budgetSliderMaximum = Math.max(
    budgetMaximum,
    selectedSkus.reduce((total, sku) => total + getBudgetSliderMaximumQty(sku) * Math.max(0, sku.unit_cost), 0),
  );
  const canAdjustBudget = selectedSkus.some((sku) => getBudgetSliderMaximumQty(sku) > getDefaultReplenishmentQty(sku));
  const budgetTarget = Math.round(budgetPercent <= 100
    ? minimumBudget + (budgetMaximum - minimumBudget) * (budgetPercent / 100)
    : budgetMaximum + (budgetSliderMaximum - budgetMaximum) * ((budgetPercent - 100) / 100));
  const sliderQuantities = useMemo(
    () => getBudgetAdjustedQuantities(selectedSkus, budgetTarget, budgetPercent),
    [selectedSkus, budgetTarget, budgetPercent],
  );
  const stockoutSliderQuantities = useMemo(
    () => Object.fromEntries(selectedOutOfStockQtyOneSkus.map((sku) => [sku.variant_id, getStockoutSliderQty(sku, stockoutQtyPercent)])),
    [selectedOutOfStockQtyOneSkus, stockoutQtyPercent],
  );
  const adjustedQuantities = useMemo(
    () => Object.fromEntries(selectedSkus.map((sku) => [
      sku.variant_id,
      quantityOverrides[sku.variant_id] ?? Math.max(
        sliderQuantities[sku.variant_id] ?? 0,
        stockoutSliderQuantities[sku.variant_id] ?? 0,
      ),
    ])),
    [selectedSkus, quantityOverrides, sliderQuantities, stockoutSliderQuantities],
  );
  const adjustedHPP = useMemo(
    () => selectedSkus.reduce((total, sku) => total + (adjustedQuantities[sku.variant_id] ?? 0) * Math.max(0, sku.unit_cost), 0),
    [selectedSkus, adjustedQuantities],
  );
  // The selected SKUs that have a photo, for the image preview of the budget dialog.
  const budgetGallery = useMemo(() => {
    const items: (GalleryItem & { variantId: string })[] = [];
    for (const sku of selectedSkus) {
      if (!sku.image_url) continue;
      const qty = adjustedQuantities[sku.variant_id] ?? 0;
      items.push({
        variantId: sku.variant_id,
        url: sku.image_url,
        name: sku.product_name,
        variation: sku.variant_name || "Default",
        sku: sku.sku,
        qty,
        price: qty * Math.max(0, sku.unit_cost),
      });
    }
    return items;
  }, [selectedSkus, adjustedQuantities]);
  const selectedTotalReplenishQty = useMemo(
    () => selectedSkus.reduce((total, sku) => total + getDefaultReplenishmentQty(sku), 0),
    [selectedSkus],
  );
  const totalAdjustedQty = useMemo(
    () => selectedSkus.reduce((total, sku) => total + (adjustedQuantities[sku.variant_id] ?? 0), 0),
    [selectedSkus, adjustedQuantities],
  );
  // Procure refuses a zero quantity, so the send waits until every SKU has at least 1.
  const zeroQtyCount = useMemo(
    () => selectedSkus.filter((sku) => (adjustedQuantities[sku.variant_id] ?? 0) <= 0).length,
    [selectedSkus, adjustedQuantities],
  );
  const hasManualOverrides = Object.keys(quantityOverrides).length > 0;
  const effectiveBudgetTarget = hasManualOverrides ? adjustedHPP : Math.max(budgetTarget, adjustedHPP);
  const stockoutQtyValues = selectedOutOfStockQtyOneSkus.map((sku) => stockoutSliderQuantities[sku.variant_id] ?? getBudgetInitialQty(sku));
  const stockoutQtyRangeLabel = stockoutQtyValues.length > 0
    ? `${stockoutQtyValues.reduce((min, qty) => Math.min(min, qty), Number.POSITIVE_INFINITY)}–${stockoutQtyValues.reduce((max, qty) => Math.max(max, qty), 0)} unit`
    : t("Pilih SKU stok 0", "Select out-of-stock SKUs");

  if (!report) return null;

  function toggleID(id: string) {
    setSelectedIDs((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  }

  function toggleProductOption(option: ReorderProductOption) {
    const isFiltered = filteredProductKeySet.has(option.key);
    setFilteredProductKeys((prev) =>
      isFiltered ? prev.filter((k) => k !== option.key) : [...prev, option.key],
    );
    setSelectedIDs((current) => {
      const next = new Set(current);
      for (const id of option.variantIDs) {
        if (isFiltered) next.delete(id);
        else next.add(id);
      }
      return Array.from(next);
    });
    setPage(1);
  }

  function removeFilteredProduct(option: ReorderProductOption) {
    setFilteredProductKeys((prev) => prev.filter((k) => k !== option.key));
    setSelectedIDs((current) => current.filter((id) => !option.variantIDs.includes(id)));
    setPage(1);
  }

  function toggleVisiblePage() {
    if (allVisibleSelected) {
      const visibleSet = new Set(visibleSkus.map((s) => s.variant_id));
      setSelectedIDs((prev) => prev.filter((id) => !visibleSet.has(id)));
    } else {
      const next = new Set(selectedIDs);
      for (const s of visibleSkus) next.add(s.variant_id);
      setSelectedIDs(Array.from(next));
    }
  }

  function selectAllFiltered() {
    setSelectedIDs(skus.map((s) => s.variant_id));
  }

  function selectAllNeedsReplenishment() {
    setSelectedIDs(needReplenishmentIDs);
  }

  function updateBudgetQuantity(sku: SKUDemandProfile, value: string | number) {
    const requestedQty = typeof value === "number" ? value : Number(value);
    if (!Number.isFinite(requestedQty)) return;
    const qty = Math.max(1, Math.min(999999, Math.floor(requestedQty)));
    const nextOverrides: Record<string, number> = { ...adjustedQuantities, [sku.variant_id]: qty };
    const nextAdjustedHPP = selectedSkus.reduce(
      (total, item) => total + (nextOverrides[item.variant_id] ?? 0) * Math.max(0, item.unit_cost),
      0,
    );
    let nextPercent = 100;
    if (nextAdjustedHPP <= budgetMaximum) {
      nextPercent =
        budgetMaximum > minimumBudget
          ? Math.round(((nextAdjustedHPP - minimumBudget) / (budgetMaximum - minimumBudget)) * 100)
          : 100;
    } else {
      nextPercent =
        budgetSliderMaximum > budgetMaximum
          ? Math.round(100 + ((nextAdjustedHPP - budgetMaximum) / (budgetSliderMaximum - budgetMaximum)) * 100)
          : 200;
    }
    setQuantityOverrides(nextOverrides);
    setBudgetPercent(Math.max(0, Math.min(200, nextPercent)));
  }

  async function downloadPDF(rowsToExport = selectedSkus, quantityOverrides?: Record<string, number>) {
    const columns = REORDER_POINT_PDF_COLUMNS.filter((column) => pdfColumns.includes(column.key));
    setPdfError(null);
    if (rowsToExport.length === 0) {
      setPdfError(t("Centang minimal satu SKU pada tabel terlebih dahulu sebelum mengunduh PDF.", "Tick at least one SKU in the table before downloading the PDF."));
      return;
    }
    if (columns.length === 0) {
      setPdfError(t("Pilih minimal satu kolom pada menu Kolom PDF.", "Pick at least one column in the PDF Columns menu."));
      return;
    }

    setIsExportingPdf(true);
    setPdfError(null);
    try {
      const [{ default: jsPDF }, { default: autoTable }] = await Promise.all([
        import("jspdf"),
        import("jspdf-autotable"),
      ]);
      const pdfRowsByParent = new Map<string, SKUDemandProfile[]>();
      for (const sku of rowsToExport) {
        const parentKey = sku.parent_sku?.trim().toLocaleLowerCase() || `variant:${sku.variant_id}`;
        const group = pdfRowsByParent.get(parentKey) ?? [];
        group.push(sku);
        pdfRowsByParent.set(parentKey, group);
      }
      const productGroups = Array.from(pdfRowsByParent.values(), (skus) => ({ skus }));
      const pdfRows = productGroups.flatMap((group) => group.skus);
      const showImage = columns.some((column) => column.key === "product_image");
      const pdfImages = showImage
        ? await Promise.all(pdfRows.map((sku) => loadPDFImage(sku.image_url)))
        : [];
      const pdfImageByVariantID = new Map(pdfRows.map((sku, index) => [sku.variant_id, pdfImages[index]]));

      const productInfoKeys = new Set(["parent_sku", "product_name", "supplier_product_link"]);
      const productInfoColumns = columns.filter((column) => productInfoKeys.has(column.key));
      const rawVariantColumns = columns.filter((column) => !productInfoKeys.has(column.key));

      // Combine product_image + sku onto a single clean "Gambar & SKU" column when both are selected
      const combineImageWithSku = showImage && rawVariantColumns.some((c) => c.key === "sku");
      const variantColumns = combineImageWithSku
        ? rawVariantColumns.filter((c) => c.key !== "product_image")
        : rawVariantColumns;

      const doc = new jsPDF({ orientation: "landscape", unit: "mm", format: "a4" });
      const generatedAt = new Date().toLocaleString(en ? "en-GB" : "id-ID");
      const pageWidth = doc.internal.pageSize.getWidth();
      const pageHeight = doc.internal.pageSize.getHeight();
      const leftMargin = 12;
      const rightMargin = 12;
      const bottomMargin = 14;
      const contentWidth = pageWidth - leftMargin - rightMargin;

      const effectiveQty = (s: SKUDemandProfile) =>
        quantityOverrides?.[s.variant_id] ?? (isReplenishmentNeeded(s) ? getDefaultReplenishmentQty(s) : 0);
      const totalReplenishUnits = rowsToExport.reduce((sum, s) => sum + effectiveQty(s), 0);
      const totalEstimatedHpp = rowsToExport.reduce((sum, s) => sum + effectiveQty(s) * Math.max(0, s.unit_cost), 0);

      // Top Branded Header Band
      doc.setFillColor(15, 23, 42);
      doc.rect(0, 0, pageWidth, 25, "F");

      doc.setFont("helvetica", "bold");
      doc.setFontSize(14.5);
      doc.setTextColor(255, 255, 255);
      doc.text("REORDER POINT & REPLENISHMENT PLAN", leftMargin, 11);

      doc.setFont("helvetica", "normal");
      doc.setFontSize(8.2);
      doc.setTextColor(186, 200, 224);
      doc.text(
        en
          ? `PROViO Demand Engine · Analysis period ${filter.days} days · Projection ${filter.horizonDays} days · Printed ${generatedAt}`
          : `PROViO Demand Engine · Periode analisis ${filter.days} hari · Proyeksi ${filter.horizonDays} hari · Dicetak ${generatedAt}`,
        leftMargin,
        17.5,
      );

      // Summary KPI Pill on Right of Header
      doc.setFont("helvetica", "bold");
      doc.setFontSize(10);
      doc.setTextColor(255, 255, 255);
      doc.text(
        en
          ? `${productGroups.length.toLocaleString("id-ID")} Parent SKUs · ${rowsToExport.length.toLocaleString("id-ID")} Variant SKUs`
          : `${productGroups.length.toLocaleString("id-ID")} SKU Induk · ${rowsToExport.length.toLocaleString("id-ID")} SKU Variasi`,
        pageWidth - rightMargin,
        11,
        { align: "right" },
      );
      doc.setFont("helvetica", "normal");
      doc.setFontSize(8.2);
      doc.setTextColor(147, 197, 253);
      doc.text(
        `Total Replenishment: +${totalReplenishUnits.toLocaleString("id-ID")} unit · ${en ? "Estimated COGS" : "Estimasi HPP"}: ${fmtIDR(totalEstimatedHpp)}`,
        pageWidth - rightMargin,
        17.5,
        { align: "right" },
      );

      let cursorY = 30;
      const lastTableY = () => (doc as typeof doc & { lastAutoTable?: { finalY: number } }).lastAutoTable?.finalY ?? cursorY;
      const thumbSize = 11.5;
      const thumbLeftPad = 2;
      const skuWithThumbLeftPad = thumbLeftPad + thumbSize + 2.5;

      for (const group of productGroups) {
        if (cursorY + 36 > pageHeight - bottomMargin) {
          doc.addPage();
          cursorY = 14;
        }

        const product = group.skus[0];
        const productLinks = Array.from(new Set(group.skus.flatMap((sku) => getSupplierProductLinks(sku, suppliers))));
        const primaryLink = productLinks[0] || "";

        if (productInfoColumns.length > 0) {
          const productInfoRow = Object.fromEntries(productInfoColumns.map((column) => {
            if (column.key === "supplier_product_link") {
              return [column.key, productLinks.length > 0 ? productLinks.join("\n") : en ? "No product link yet" : "Belum ada link produk"];
            }
            if (column.key === "parent_sku") {
              return [column.key, product.parent_sku || product.sku || "—"];
            }
            return [column.key, String(column.value(product, en))];
          })) as Record<string, string>;

          const hasParentCol = productInfoColumns.some((c) => c.key === "parent_sku");
          const hasNameCol = productInfoColumns.some((c) => c.key === "product_name");
          const hasLinkCol = productInfoColumns.some((c) => c.key === "supplier_product_link");
          const infoColStyles: Record<string, { cellWidth?: number; font?: "helvetica" | "courier"; fontStyle?: "normal" | "bold"; textColor?: [number, number, number] }> = {};
          if (hasParentCol && hasNameCol && hasLinkCol) {
            infoColStyles.parent_sku = { cellWidth: 42, font: "courier", fontStyle: "bold" };
            infoColStyles.product_name = { cellWidth: 105, fontStyle: "bold" };
            infoColStyles.supplier_product_link = {
              cellWidth: contentWidth - 147,
              textColor: productLinks.length > 0 ? [0, 102, 204] : [148, 163, 184],
            };
          } else {
            if (hasParentCol) infoColStyles.parent_sku = { cellWidth: 46, font: "courier", fontStyle: "bold" };
            if (hasNameCol) infoColStyles.product_name = { fontStyle: "bold" };
            if (hasLinkCol) {
              infoColStyles.supplier_product_link = {
                textColor: productLinks.length > 0 ? [0, 102, 204] : [148, 163, 184],
              };
            }
          }

          autoTable(doc, {
            startY: cursorY,
            columns: productInfoColumns.map((column) => ({ header: pdfLabel(column, en), dataKey: column.key })),
            body: [productInfoRow],
            theme: "grid",
            headStyles: {
              fillColor: [0, 122, 255],
              textColor: [255, 255, 255],
              fontSize: 7.8,
              fontStyle: "bold",
              cellPadding: { top: 2, right: 2.8, bottom: 2, left: 2.8 },
            },
            bodyStyles: {
              fillColor: [239, 246, 255],
              textColor: [15, 23, 42],
              fontSize: 8,
              cellPadding: 2.8,
              lineColor: [191, 219, 254],
              lineWidth: 0.2,
              overflow: "linebreak",
            },
            columnStyles: infoColStyles,
            didDrawCell: (data) => {
              if (data.section === "body" && data.column.dataKey === "supplier_product_link" && primaryLink) {
                doc.link(data.cell.x, data.cell.y, data.cell.width, data.cell.height, { url: primaryLink });
              }
            },
            margin: { left: leftMargin, right: rightMargin, bottom: bottomMargin },
          });
          cursorY = lastTableY() + 1.5;
        }

        if (variantColumns.length > 0) {
          if (cursorY + 22 > pageHeight - bottomMargin) {
            doc.addPage();
            cursorY = 14;
          }

          const pdfVariantHeaders = [
            { header: "No", dataKey: "__no" },
            ...variantColumns.map((column) => ({
              header: combineImageWithSku && column.key === "sku" ? (en ? "Image & Variant SKU" : "Gambar & SKU Variasi") : pdfLabel(column, en),
              dataKey: column.key,
            })),
          ];

          const variantRows: Array<Record<string, string>> = group.skus.map((sku, idx) => {
            const row: Record<string, string> = { __no: String(idx + 1) };
            for (const column of variantColumns) {
              if (column.key === "product_image") {
                row[column.key] = "";
              } else if (column.key === "replenishment" && quantityOverrides?.[sku.variant_id] != null) {
                row[column.key] = `+${quantityOverrides[sku.variant_id].toLocaleString("id-ID")} unit`;
              } else {
                row[column.key] = column.value(sku, en);
              }
            }
            return row;
          });

          const varColStyles: Record<string, { cellWidth?: number; halign?: "left" | "center" | "right"; font?: "helvetica" | "courier"; fontStyle?: "normal" | "bold"; cellPadding?: number | { top: number; right: number; bottom: number; left: number }; textColor?: [number, number, number] }> = {
            __no: { cellWidth: 9, halign: "center" },
          };
          for (const col of variantColumns) {
            if (col.key === "product_image") {
              varColStyles[col.key] = { cellWidth: thumbSize + 4, halign: "center" };
            } else if (col.key === "sku") {
              varColStyles[col.key] = combineImageWithSku
                ? {
                  cellWidth: 56,
                  font: "courier",
                  fontStyle: "bold",
                  cellPadding: { top: 2.2, right: 2.5, bottom: 2.2, left: skuWithThumbLeftPad },
                }
                : { cellWidth: 44, font: "courier", fontStyle: "bold" };
            } else if (col.key === "replenishment") {
              varColStyles[col.key] = { halign: "right", fontStyle: "bold", textColor: [225, 29, 72] };
            } else if (col.align === "right") {
              varColStyles[col.key] = { halign: "right" };
            }
          }

          autoTable(doc, {
            startY: cursorY,
            columns: pdfVariantHeaders,
            body: variantRows,
            theme: "grid",
            headStyles: {
              fillColor: [226, 232, 240],
              textColor: [30, 41, 59],
              fontSize: 7.5,
              fontStyle: "bold",
              cellPadding: 2.2,
            },
            bodyStyles: {
              textColor: [15, 23, 42],
              fontSize: 7.6,
              cellPadding: 2.2,
              minCellHeight: showImage ? thumbSize + 3.4 : 0,
              valign: "middle",
              lineColor: [226, 232, 240],
              lineWidth: 0.2,
              overflow: "linebreak",
            },
            alternateRowStyles: {
              fillColor: [248, 250, 252],
            },
            columnStyles: varColStyles,
            margin: { left: leftMargin, right: rightMargin, bottom: bottomMargin },
            horizontalPageBreak: true,
            horizontalPageBreakRepeat: [0],
            didDrawCell: (data) => {
              if (data.section !== "body" || !showImage) return;
              const targetKey = combineImageWithSku ? "sku" : "product_image";
              if (data.column.dataKey !== targetKey) return;
              const sku = group.skus[data.row.index];
              const image = sku ? pdfImageByVariantID.get(sku.variant_id) : null;
              const imgX = combineImageWithSku
                ? data.cell.x + thumbLeftPad
                : data.cell.x + (data.cell.width - thumbSize) / 2;
              const imgY = data.cell.y + (data.cell.height - thumbSize) / 2;
              if (image) {
                doc.addImage(image, "JPEG", imgX, imgY, thumbSize, thumbSize);
                doc.setDrawColor(226, 232, 240);
                doc.setLineWidth(0.2);
                doc.rect(imgX, imgY, thumbSize, thumbSize, "S");
              } else {
                doc.setFillColor(241, 245, 249);
                doc.setDrawColor(203, 213, 225);
                doc.setLineWidth(0.2);
                doc.roundedRect(imgX, imgY, thumbSize, thumbSize, 1, 1, "FD");
                doc.setFont("helvetica", "normal");
                doc.setFontSize(5);
                doc.setTextColor(148, 163, 184);
                doc.text("NO IMG", imgX + thumbSize / 2, imgY + thumbSize / 2 + 0.8, { align: "center" });
              }
            },
          });
          cursorY = lastTableY() + 6;
        } else {
          cursorY += 5;
        }
      }

      // Page Numbering Footer across all pages
      const totalPages = doc.getNumberOfPages?.() ?? doc.internal.pages.length - 1;
      for (let i = 1; i <= totalPages; i++) {
        doc.setPage(i);
        doc.setFont("helvetica", "normal");
        doc.setFontSize(7.5);
        doc.setTextColor(148, 163, 184);
        doc.text(
          en
            ? `PROViO Reorder Point & Replenishment · ${productGroups.length} Parent SKUs (${rowsToExport.length} Variant SKUs) · Page ${i} of ${totalPages}`
            : `PROViO Reorder Point & Replenishment · ${productGroups.length} SKU Induk (${rowsToExport.length} SKU Variasi) · Halaman ${i} dari ${totalPages}`,
          pageWidth / 2,
          pageHeight - 6,
          { align: "center" },
        );
      }

      doc.save(`reorder-point-${new Date().toISOString().slice(0, 10)}.pdf`);
    } catch (error) {
      setPdfError(`${t("Gagal membuat PDF", "Could not create the PDF")}: ${errorMessage(error)}`);
    } finally {
      setIsExportingPdf(false);
    }
  }

  return (
    <div className="space-y-4">
      {banner && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-emerald-300 bg-emerald-50 p-3 text-xs font-semibold text-emerald-900">
          <span className="inline-flex items-center gap-2">
            <CheckCircle2 className="h-4 w-4 text-emerald-600" />
            <span>{banner}</span>
          </span>
          <div className="flex items-center gap-3">
            <Link
              href="/purchase/orders/new?from=demand"
              className="inline-flex items-center gap-1 rounded-lg bg-[#007AFF] px-3 py-1 text-[11.5px] font-bold text-white hover:bg-[#0062CC]"
            >
              <span>{t("Review & Buat PO Sekarang", "Review & Create PO Now")}</span>
              <ArrowRight className="h-3.5 w-3.5" />
            </Link>
            <button
              type="button"
              onClick={() => setBanner(null)}
              className="text-[11px] font-bold text-emerald-700 hover:underline"
            >
              {t("Tutup", "Close")}
            </button>
          </div>
        </div>
      )}

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        {[
          { label: t("SKU dianalisis", "SKUs analysed"), value: allSortedSkus.length, note: t("Total variasi produk", "Total product variants"), icon: Boxes, tone: isDark ? "bg-blue-500/10 text-blue-300" : "bg-blue-50 text-blue-600" },
          { label: t("Perlu replenishment", "Need replenishment"), value: needReplenishmentIDs.length, note: t("Termasuk stok kosong", "Including out of stock"), icon: AlertTriangle, tone: isDark ? "bg-amber-500/10 text-amber-300" : "bg-amber-50 text-amber-600" },
          { label: t("Stok habis", "Out of stock"), value: outOfStockCount, note: t("Stok tersedia 0", "Available stock 0"), icon: PackageX, tone: isDark ? "bg-rose-500/10 text-rose-300" : "bg-rose-50 text-rose-600" },
          { label: t("Estimasi HPP pilihan", "Estimated COGS of selection"), value: fmtIDR(estimatedSelectedHPP), note: `${selectedSkus.length} SKU · ${selectedTotalReplenishQty.toLocaleString("id-ID")} unit`, icon: Coins, tone: isDark ? "bg-emerald-500/10 text-emerald-300" : "bg-emerald-50 text-emerald-600" },
        ].map((card) => {
          const Icon = card.icon;
          return (
            <div
              key={card.label}
              className={cn(
                "rounded-2xl border px-4 py-3 shadow-2xs",
                isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white",
              )}
            >
              <div className="flex items-start justify-between gap-3">
                <div>
                  <p className={cn("text-[10px] font-bold uppercase tracking-[0.12em]", isDark ? "text-slate-400" : "text-slate-500")}>{card.label}</p>
                  <p className={cn("mt-2 text-xl font-bold tabular-nums", isDark ? "text-slate-100" : "text-slate-900")}>{typeof card.value === "number" ? card.value.toLocaleString("id-ID") : card.value}</p>
                  <p className="mt-1 text-[10.5px] text-slate-500">{card.note}</p>
                </div>
                <span className={cn("flex h-9 w-9 items-center justify-center rounded-xl", card.tone)}>
                  <Icon className="h-4 w-4" />
                </span>
              </div>
            </div>
          );
        })}
      </div>

      <div className={cn(
        "flex flex-wrap items-center justify-between gap-3 rounded-2xl border p-4 shadow-2xs",
        isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white",
      )}>
        <div className="space-y-1.5">
          <p className={cn("text-sm font-bold", isDark ? "text-slate-100" : "text-slate-900")}>Reorder Point & Replenishment</p>
          <p className="text-xs text-slate-500">
            {t("Rumus", "Formula")}: <strong>Reorder Point = (Average Daily Demand × Supplier Lead Time) + Safety Stock</strong>.{" "}
            {t("Purchase Order tidak dibuat otomatis — rekomendasi dikirim ke", "Purchase orders are not created automatically — recommendations go to")}{" "}
            <strong>PROViO Procure</strong>.
          </p>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => {
                setOnlyNeedsReplenishment((v) => !v);
                setPage(1);
              }}
              className={cn(
                "rounded-lg border px-2.5 py-1 text-[11.5px] font-semibold transition",
                onlyNeedsReplenishment
                  ? "border-[#007AFF] bg-[#007AFF]/10 text-[#007AFF]"
                  : isDark
                    ? "border-slate-700 bg-slate-900 text-slate-300 hover:bg-slate-800"
                    : "border-slate-200 bg-white text-slate-600 hover:bg-slate-50",
              )}
            >
              {onlyNeedsReplenishment
                ? t("Filter Aktif: Perlu Replenishment ({n})", "Active filter: Needs replenishment ({n})", { n: needReplenishmentIDs.length.toLocaleString("id-ID") })
                : t("Tampilkan Perlu Replenishment Saja ({n})", "Show only needing replenishment ({n})", { n: needReplenishmentIDs.length.toLocaleString("id-ID") })}
            </button>

            {needReplenishmentIDs.length > 0 && (
              <button
                type="button"
                onClick={selectAllNeedsReplenishment}
                className={cn(
                  "rounded-lg border px-2.5 py-1 text-[11.5px] font-semibold transition",
                  isDark
                    ? "border-slate-700 bg-slate-900 text-[#60A5FA] hover:bg-slate-800"
                    : "border-blue-200 bg-blue-50/70 text-[#007AFF] hover:bg-blue-100/70",
                )}
              >
                {t("Pilih Semua yang Perlu Replenishment ({n})", "Select all needing replenishment ({n})", { n: needReplenishmentIDs.length.toLocaleString("id-ID") })}
              </button>
            )}

            {highIDs.length > 0 && (
              <button
                type="button"
                onClick={() => setSelectedIDs(highIDs)}
                className="rounded-lg border border-rose-200 bg-rose-50 px-2.5 py-1 text-[11.5px] font-semibold text-rose-700 transition hover:bg-rose-100"
              >
                {t("Pilih Prioritas Tinggi ({n})", "Select high priority ({n})", { n: highIDs.length.toLocaleString("id-ID") })}
              </button>
            )}

            <button
              type="button"
              onClick={() => (allFilteredSelected ? setSelectedIDs([]) : selectAllFiltered())}
              className={cn(
                "rounded-lg border px-2.5 py-1 text-[11.5px] font-semibold transition",
                isDark
                  ? "border-slate-700 bg-slate-900 text-slate-200 hover:bg-slate-800"
                  : "border-slate-200 bg-white text-slate-700 hover:bg-slate-50",
              )}
            >
              {allFilteredSelected
                ? t("Batalkan Pilih Semua ({n})", "Unselect all ({n})", { n: skus.length.toLocaleString("id-ID") })
                : t("Pilih Semua SKU ({n})", "Select all SKUs ({n})", { n: skus.length.toLocaleString("id-ID") })}
            </button>

            {selectedIDs.length > 0 && (
              <button
                type="button"
                onClick={() => {
                  setSelectedIDs([]);
                  setFilteredProductKeys([]);
                  setPage(1);
                }}
                className="text-[11.5px] font-semibold text-rose-600 hover:underline"
              >
                {t("Reset Pilihan ({n})", "Clear selection ({n})", { n: selectedIDs.length.toLocaleString("id-ID") })}
              </button>
            )}
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div className={cn(
            "inline-flex items-center rounded-xl border p-0.5 shadow-2xs",
            isDark ? "border-slate-700 bg-slate-900" : "border-slate-200 bg-slate-50/80",
          )}>
            <button
              ref={pdfColumnButtonRef}
              type="button"
              aria-expanded={pdfColumnMenuOpen}
              aria-haspopup="dialog"
              aria-controls="reorder-point-pdf-column-menu"
              onClick={(event) => {
                if (pdfColumnMenuOpen) {
                  setPdfColumnMenuOpen(false);
                  return;
                }
                setPdfColumnMenuPosition(getPDFColumnMenuPosition(event.currentTarget));
                setPdfColumnMenuOpen(true);
              }}
              className={cn(
                "inline-flex items-center gap-1.5 rounded-[10px] px-3 py-1.5 text-xs font-semibold transition",
                pdfColumnMenuOpen
                  ? isDark ? "bg-slate-800 text-white" : "bg-white text-[#007AFF] shadow-2xs"
                  : isDark ? "text-slate-200 hover:bg-slate-800" : "text-slate-700 hover:bg-white",
              )}
            >
              <Columns3 className="h-3.5 w-3.5 text-[#007AFF]" />
              <span>{t("Kolom PDF", "PDF Columns")}</span>
              <span className={cn(
                "rounded-md px-1.5 py-0.5 text-[10.5px] font-bold tabular-nums",
                isDark ? "bg-slate-800 text-slate-300" : "bg-slate-200/70 text-slate-700",
              )}>
                {pdfColumns.length}/{REORDER_POINT_PDF_COLUMNS.length}
              </span>
            </button>

            <button
              type="button"
              disabled={isExportingPdf}
              onClick={() => void downloadPDF()}
              title={
                selectedSkus.length === 0
                  ? t("Pilih minimal 1 SKU pada tabel untuk mengunduh PDF", "Select at least 1 SKU in the table to download the PDF")
                  : t("Unduh PDF untuk {n} SKU terpilih", "Download the PDF for {n} selected SKUs", { n: selectedSkus.length })
              }
              className={cn(
                "inline-flex items-center gap-1.5 rounded-[10px] px-3.5 py-1.5 text-xs font-semibold transition disabled:cursor-not-allowed disabled:opacity-60",
                selectedSkus.length > 0
                  ? "bg-[#007AFF] text-white shadow-xs hover:bg-[#0066D6]"
                  : isDark
                    ? "bg-slate-800 text-slate-300 hover:bg-slate-700"
                    : "bg-white text-slate-700 shadow-2xs hover:bg-slate-100",
              )}
            >
              {isExportingPdf ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <FileDown className="h-3.5 w-3.5" />}
              <span>
                {isExportingPdf
                  ? t("Menyiapkan PDF...", "Preparing PDF...")
                  : selectedSkus.length > 0
                    ? t("Unduh PDF ({n} SKU)", "Download PDF ({n} SKUs)", { n: selectedSkus.length.toLocaleString("id-ID") })
                    : t("Unduh PDF", "Download PDF")}
              </span>
            </button>
          </div>

          {pdfColumnMenuOpen && pdfColumnMenuPosition && createPortal(
            <div
              ref={pdfColumnMenuRef}
              id="reorder-point-pdf-column-menu"
              role="dialog"
              aria-label={t("Pilih kolom PDF", "Choose PDF columns")}
              style={{
                position: "fixed",
                top: pdfColumnMenuPosition.top,
                left: pdfColumnMenuPosition.left,
                width: pdfColumnMenuPosition.width,
                maxHeight: pdfColumnMenuPosition.maxHeight,
              }}
              className={cn(
                "z-[10000] flex flex-col overflow-hidden rounded-2xl border shadow-2xl",
                isDark ? "border-slate-700 bg-slate-900 text-slate-200" : "border-slate-200 bg-white text-slate-700",
              )}
            >
              <div className={cn(
                "flex items-center justify-between gap-2 border-b px-3.5 py-2.5",
                isDark ? "border-slate-800 bg-slate-950/60" : "border-slate-100 bg-slate-50/80",
              )}>
                <div>
                  <p className="text-xs font-bold">{t("Pengaturan Kolom PDF", "PDF Column Settings")}</p>
                  <p className="text-[10.5px] text-slate-500">{t("{n} dari {total} kolom aktif", "{n} of {total} columns on", { n: pdfColumns.length, total: REORDER_POINT_PDF_COLUMNS.length })}</p>
                </div>
                <button
                  type="button"
                  onClick={() => setPdfColumnMenuOpen(false)}
                  aria-label={t("Tutup menu kolom PDF", "Close the PDF column menu")}
                  className="rounded-lg p-1 text-slate-400 hover:bg-slate-200/60 hover:text-slate-600 dark:hover:bg-slate-800"
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              </div>

              <div className={cn(
                "flex flex-wrap items-center gap-1.5 border-b px-3.5 py-2 text-[10.5px]",
                isDark ? "border-slate-800" : "border-slate-100",
              )}>
                <button
                  type="button"
                  onClick={() => setPdfColumns([...DEFAULT_REORDER_POINT_PDF_COLUMNS])}
                  className={cn(
                    "rounded-md border px-2 py-0.5 font-semibold transition",
                    isDark ? "border-slate-700 bg-slate-800 text-slate-200 hover:bg-slate-700" : "border-blue-200 bg-blue-50 text-[#007AFF] hover:bg-blue-100",
                  )}
                >
                  {t("Ringkas (Default)", "Compact (Default)")}
                </button>
                <button
                  type="button"
                  onClick={() => setPdfColumns(REORDER_POINT_PDF_COLUMNS.map((column) => column.key))}
                  className={cn(
                    "rounded-md border px-2 py-0.5 font-semibold transition",
                    isDark ? "border-slate-700 bg-slate-800 text-slate-200 hover:bg-slate-700" : "border-slate-200 bg-white text-slate-700 hover:bg-slate-50",
                  )}
                >
                  {t("Pilih Semua", "Select all")}
                </button>
                <button
                  type="button"
                  onClick={() => setPdfColumns([])}
                  className="ml-auto font-semibold text-slate-400 hover:text-rose-600"
                >
                  {t("Reset", "Reset")}
                </button>
              </div>

              <div className="space-y-3 overflow-y-auto px-3.5 py-3">
                {(["Produk Induk", "Variasi", "Profit & Finance", "Stok & Perencanaan"] as const).map((section) => {
                  const sectionCols = REORDER_POINT_PDF_COLUMNS.filter((c) => c.section === section);
                  return (
                    <div key={section}>
                      <p className="mb-1.5 text-[10px] font-bold uppercase tracking-wider text-slate-400">{pdfSection(section, en)}</p>
                      <div className="grid grid-cols-2 gap-1">
                        {sectionCols.map((column) => {
                          const checked = pdfColumns.includes(column.key);
                          return (
                            <label
                              key={column.key}
                              className={cn(
                                "flex cursor-pointer items-center gap-2 rounded-lg border px-2 py-1.5 text-[11.5px] transition select-none",
                                checked
                                  ? isDark
                                    ? "border-blue-500/40 bg-blue-950/40 font-semibold text-blue-200"
                                    : "border-blue-200 bg-blue-50/70 font-semibold text-slate-900"
                                  : isDark
                                    ? "border-slate-800 hover:bg-slate-800/60"
                                    : "border-slate-200/70 hover:bg-slate-50",
                              )}
                            >
                              <input
                                type="checkbox"
                                checked={checked}
                                onChange={(event) => setPdfColumns((current) => event.target.checked
                                  ? [...current, column.key]
                                  : current.filter((key) => key !== column.key))}
                                className="h-3.5 w-3.5 shrink-0 rounded border-slate-300 text-[#007AFF]"
                              />
                              <span className="truncate">{pdfLabel(column, en)}</span>
                            </label>
                          );
                        })}
                      </div>
                    </div>
                  );
                })}
              </div>
            </div>,
            document.body,
          )}

          {selectedSkus.length > 0 && (
            <button
              type="button"
              disabled={sendBulkMut.isPending}
              onClick={() => {
                setBudgetPercent(100);
                setStockoutQtyPercent(0);
                setQuantityOverrides({});
                setPdfError(null);
                setBudgetImageIndex(null);
                setBudgetDialogOpen(true);
              }}
              className="inline-flex items-center gap-1.5 rounded-xl bg-emerald-600 px-4 py-2 text-xs font-semibold text-white shadow-xs hover:bg-emerald-700 disabled:opacity-60"
            >
              {sendBulkMut.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Send className="h-3.5 w-3.5" />}
              {t("Kirim {n} SKU ke PROViO Procure", "Send {n} SKUs to PROViO Procure", { n: selectedSkus.length.toLocaleString("id-ID") })}
            </button>
          )}
          {selectedSkus.length > 0 && (
            <div
              title={t("Estimasi kuantitas replenishment × biaya per unit (HPP), belum termasuk biaya tambahan.", "Estimated replenishment quantity × unit cost (COGS), excluding extra costs.")}
              className={cn(
                "rounded-xl border px-3.5 py-2 text-xs",
                isDark ? "border-slate-700 bg-slate-900" : "border-slate-200 bg-white",
              )}
            >
              <span className="mr-2 text-slate-500">{t("Estimasi total HPP", "Estimated total COGS")}</span>
              <strong className="tabular-nums">{fmtIDR(estimatedSelectedHPP)}</strong>
            </div>
          )}
        </div>
      </div>

      {pdfError && !budgetDialogOpen && (
        <div
          id="pdf-export-error"
          role="alert"
          className={cn(
            "flex items-center justify-between gap-2 rounded-xl border px-3.5 py-2.5 text-xs font-semibold",
            isDark ? "border-rose-900/70 bg-rose-950/40 text-rose-200" : "border-rose-200 bg-rose-50 text-rose-700",
          )}
        >
          <span className="inline-flex items-center gap-2">
            <AlertTriangle className="h-4 w-4 shrink-0" />
            <span>{pdfError}</span>
          </span>
          <button type="button" onClick={() => setPdfError(null)} className="text-[11px] underline">
            {t("Tutup", "Close")}
          </button>
        </div>
      )}

      {salesDetailSku && createPortal(
        <div
          className="fixed inset-0 z-[100] flex items-center justify-center bg-slate-950/60 p-4 backdrop-blur-[2px]"
          role="dialog"
          aria-modal="true"
          aria-label={t("Detail Data Penjualan & Demand", "Sales & demand details")}
          onClick={() => setSalesDetailSku(null)}
        >
          <div
            className="flex max-h-[88vh] w-full max-w-2xl flex-col overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-2xl"
            onClick={(event) => event.stopPropagation()}
          >
            <div className="flex items-start justify-between gap-3 border-b border-slate-200 bg-slate-50 px-5 py-4">
              <div className="flex min-w-0 items-center gap-3">
                <ProductThumb src={salesDetailSku.image_url} alt={salesDetailSku.product_name} size={44} />
                <div className="min-w-0">
                  <p className="text-[10.5px] font-bold tracking-wider text-[#007AFF] uppercase">
                    {t("Data Penjualan & Demand · {n} Hari Terakhir", "Sales & Demand · Last {n} Days", { n: salesDetailSku.period_days })}
                  </p>
                  <h3 className="truncate text-sm font-bold text-slate-900">{salesDetailSku.product_name}</h3>
                  <p className="truncate font-mono text-[11px] text-slate-500">
                    {salesDetailSku.sku} · {salesDetailSku.variant_name || "Default"}
                    {salesDetailSku.parent_sku ? ` · ${t("Induk", "Parent")}: ${salesDetailSku.parent_sku}` : ""}
                  </p>
                </div>
              </div>
              <button
                type="button"
                onClick={() => setSalesDetailSku(null)}
                aria-label={t("Tutup detail penjualan", "Close sales details")}
                className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-200/70 hover:text-slate-700"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="space-y-4 overflow-y-auto px-5 py-4 text-xs">
              <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                <div className="rounded-xl border border-slate-200 bg-slate-50 p-3">
                  <p className="text-[10.5px] font-semibold text-slate-500">{t("Total Terjual", "Total Sold")}</p>
                  <p className="mt-1 text-base font-extrabold tabular-nums text-slate-900">
                    {salesDetailSku.total_observed_units.toLocaleString("id-ID")} unit
                  </p>
                  <p className="mt-0.5 text-[10.5px] text-slate-500">
                    {salesDetailSku.total_orders.toLocaleString("id-ID")} {t("pesanan", "orders")}
                  </p>
                </div>
                <div className="rounded-xl border border-blue-200 bg-blue-50/70 p-3">
                  <p className="text-[10.5px] font-semibold text-blue-700">{t("Demand Harian", "Daily Demand")}</p>
                  <p className="mt-1 text-base font-extrabold tabular-nums text-blue-900">
                    {salesDetailSku.forecast_daily_demand.toFixed(2)}/{t("hr", "day")}
                  </p>
                  <p className="mt-0.5 text-[10.5px] text-blue-700">
                    Obs: {salesDetailSku.observed_daily_demand.toFixed(2)}/{t("hr", "day")}
                  </p>
                </div>
                <div className="rounded-xl border border-emerald-200 bg-emerald-50/70 p-3">
                  <p className="text-[10.5px] font-semibold text-emerald-700">
                    {t("Prediksi {n} Hari", "{n}-Day Forecast", { n: salesDetailSku.forecast_horizon_days })}
                  </p>
                  <p className="mt-1 text-base font-extrabold tabular-nums text-emerald-900">
                    {salesDetailSku.predicted_units.toLocaleString("id-ID")} unit
                  </p>
                  <p className="mt-0.5 text-[10.5px] text-emerald-700">
                    Confidence {salesDetailSku.confidence_pct.toFixed(0)}%
                  </p>
                </div>
                <div className="rounded-xl border border-slate-200 bg-slate-50 p-3">
                  <p className="text-[10.5px] font-semibold text-slate-500">{t("Tren vs Periode Lalu", "Trend vs Previous Period")}</p>
                  <p
                    className={cn(
                      "mt-1 text-base font-extrabold tabular-nums",
                      salesDetailSku.demand_growth_pct >= 0 ? "text-emerald-600" : "text-rose-600",
                    )}
                  >
                    {salesDetailSku.demand_growth_pct >= 0 ? "+" : ""}
                    {salesDetailSku.demand_growth_pct.toFixed(1)}%
                  </p>
                  <p className="mt-0.5 text-[10.5px] text-slate-500">
                    {t("Lalu", "Previous")}: {salesDetailSku.prev_period_units.toLocaleString("id-ID")} unit
                  </p>
                </div>
              </div>

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div className="rounded-xl border border-slate-200 p-3.5">
                  <div className="flex items-center justify-between">
                    <span className="font-bold text-slate-800">{t("Penjualan Organik", "Organic Sales")}</span>
                    <span className="rounded-md bg-emerald-50 px-2 py-0.5 text-[10.5px] font-bold text-emerald-700">
                      {salesDetailSku.organic_velocity.toFixed(2)}/{t("hr", "day")}
                    </span>
                  </div>
                  <dl className="mt-2.5 space-y-1.5 text-[11.5px]">
                    <div className="flex justify-between">
                      <dt className="text-slate-500">{t("Unit Terjual", "Units Sold")}</dt>
                      <dd className="font-bold tabular-nums text-slate-900">
                        {salesDetailSku.organic_units.toLocaleString("id-ID")} unit ({salesDetailSku.organic_orders.toLocaleString("id-ID")} {t("pesanan", "orders")})
                      </dd>
                    </div>
                    <div className="flex justify-between">
                      <dt className="text-slate-500">{t("Omzet Organik", "Organic Revenue")}</dt>
                      <dd className="font-bold tabular-nums text-slate-900">{fmtIDR(salesDetailSku.organic_revenue)}</dd>
                    </div>
                  </dl>
                </div>

                <div className="rounded-xl border border-slate-200 p-3.5">
                  <div className="flex items-center justify-between">
                    <span className="font-bold text-slate-800">{t("Penjualan Iklan (Paid Ads)", "Ad Sales (Paid Ads)")}</span>
                    <span className="rounded-md bg-amber-50 px-2 py-0.5 text-[10.5px] font-bold text-amber-700">
                      {salesDetailSku.paid_ads_velocity.toFixed(2)}/{t("hr", "day")} · {salesDetailSku.paid_share_pct.toFixed(0)}%
                    </span>
                  </div>
                  <dl className="mt-2.5 space-y-1.5 text-[11.5px]">
                    <div className="flex justify-between">
                      <dt className="text-slate-500">{t("Unit dari Iklan", "Units from Ads")}</dt>
                      <dd className="font-bold tabular-nums text-slate-900">
                        {salesDetailSku.paid_ads_units.toLocaleString("id-ID")} unit
                      </dd>
                    </div>
                    <div className="flex justify-between">
                      <dt className="text-slate-500">{t("Omzet / Biaya Iklan", "Revenue / Ad Spend")}</dt>
                      <dd className="font-bold tabular-nums text-slate-900">
                        {fmtIDR(salesDetailSku.paid_ads_revenue)} / {fmtIDR(salesDetailSku.ad_spend)}
                      </dd>
                    </div>
                  </dl>
                </div>
              </div>

              <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2.5 text-[11.5px] text-slate-600">
                <span>
                  {t("Hari aktif berstok", "Days in stock")}: <strong className="text-slate-900">{salesDetailSku.active_in_stock_days} {t("hari", "days")}</strong> · {t("Hari stok kosong", "Days out of stock")}:{" "}
                  <strong className={salesDetailSku.stockout_days_detected > 0 ? "text-rose-600" : "text-slate-900"}>
                    {salesDetailSku.stockout_days_detected} {t("hari", "days")}
                  </strong>
                </span>
                <span>
                  Adjusted Demand: <strong className="font-mono text-slate-900">{salesDetailSku.adjusted_daily_demand.toFixed(2)}/{t("hr", "day")}</strong>
                </span>
              </div>

              <div className="overflow-hidden rounded-xl border border-slate-200">
                <div className="flex items-center justify-between border-b border-slate-200 bg-slate-50 px-3.5 py-2">
                  <span className="text-[11px] font-bold tracking-wider text-slate-600 uppercase">
                    {t("Riwayat Transaksi ({n})", "Transaction History ({n})", { n: salesTxItems.length })}
                  </span>
                  <span className="text-[10.5px] text-slate-500">{t("Maks. 100 transaksi terbaru", "Latest 100 transactions max")}</span>
                </div>
                <div className="max-h-60 overflow-y-auto">
                  {salesTxLoading ? (
                    <p className="px-3.5 py-6 text-center text-slate-500">{t("Memuat riwayat transaksi…", "Loading transaction history…")}</p>
                  ) : salesTxItems.length === 0 ? (
                    <p className="px-3.5 py-6 text-center text-slate-500">
                      {t("Belum ada transaksi tercatat untuk SKU ini dalam {n} hari terakhir.", "No transactions recorded for this SKU in the last {n} days.", { n: salesDetailSku.period_days })}
                    </p>
                  ) : (
                    <table className="w-full border-collapse text-left text-[11.5px]">
                      <thead className="sticky top-0 bg-white text-[10px] font-bold tracking-wider text-slate-500 uppercase shadow-[0_1px_0_0_#e2e8f0]">
                        <tr>
                          <th className="px-3 py-2">{t("Pesanan", "Order")}</th>
                          <th className="px-2 py-2 text-right">Qty</th>
                          <th className="px-3 py-2 text-right">Total</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-slate-100">
                        {salesTxItems.map((tx, idx) => (
                          <tr key={`${tx.order_id}-${idx}`} className="hover:bg-slate-50">
                            <td className="px-3 py-2">
                              <p className="font-mono font-bold text-slate-900">{tx.external_order_sn}</p>
                              <p className="text-[10.5px] text-slate-500">
                                {tx.order_date} · {tx.store_name || "—"} · {tx.order_status}
                              </p>
                            </td>
                            <td className="px-2 py-2 text-right font-mono font-bold tabular-nums text-slate-800">
                              {tx.quantity.toLocaleString("id-ID")}
                            </td>
                            <td className="px-3 py-2 text-right font-mono font-semibold tabular-nums text-slate-900">
                              {fmtIDR(tx.line_total)}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  )}
                </div>
              </div>
            </div>

            <div className="flex justify-end border-t border-slate-200 bg-slate-50 px-5 py-3">
              <button
                type="button"
                onClick={() => setSalesDetailSku(null)}
                className="h-8 rounded-lg border border-slate-300 bg-white px-3.5 text-xs font-semibold text-slate-700 hover:bg-slate-100"
              >
                {t("Tutup", "Close")}
              </button>
            </div>
          </div>
        </div>,
        document.body,
      )}

      {budgetDialogOpen && createPortal(
        // One scroll layer at most: the dialog fits 20+ SKUs on a laptop screen (compact
        // grid), and only a very large selection or a short screen scrolls the whole
        // overlay. No scroll area inside the dialog.
        <div
          className="fixed inset-0 z-[11000] overflow-y-auto bg-slate-950/55 backdrop-blur-[2px]"
          onClick={() => !sendBulkMut.isPending && setBudgetDialogOpen(false)}
        >
          <div className="flex min-h-full items-center justify-center p-3">
            <section
              role="dialog"
              aria-modal="true"
              aria-labelledby="replenishment-budget-title"
              onClick={(event) => event.stopPropagation()}
              className="flex w-full max-w-[1200px] flex-col rounded-2xl border border-slate-200 bg-white shadow-2xl"
            >
              <div className="flex items-start justify-between gap-3 border-b border-slate-200 px-5 py-3">
                <div className="min-w-0">
                  <h2 id="replenishment-budget-title" className="text-[15px] font-bold text-slate-900">{t("Sesuaikan Budget Replenishment", "Adjust Replenishment Budget")}</h2>
                  <p className="mt-0.5 text-[11.5px] text-slate-500">{t("Kuantitas setiap SKU disesuaikan agar estimasi total HPP tidak melewati budget.", "Each SKU's quantity is adjusted so the estimated total COGS stays within the budget.")}</p>
                </div>
                <button
                  type="button"
                  disabled={sendBulkMut.isPending}
                  onClick={() => setBudgetDialogOpen(false)}
                  aria-label={t("Tutup penyesuaian budget", "Close budget adjustment")}
                  className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-100 disabled:opacity-50"
                >
                  <X className="h-4 w-4" />
                </button>
              </div>

              <div className="space-y-2.5 px-5 py-2.5">
                <div className="grid gap-2.5 lg:grid-cols-[minmax(0,1.15fr)_minmax(0,1fr)]">
                  <div className="grid grid-cols-3 gap-2">
                    <div className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-2">
                      <p className="truncate text-[10.5px] text-slate-500">{t("SKU terpilih & Total Qty", "Selected SKUs & Total Qty")}</p>
                      <p className="mt-0.5 text-[13px] font-bold tabular-nums text-slate-900">
                        {selectedSkus.length} SKU · {totalAdjustedQty.toLocaleString("id-ID")} unit
                      </p>
                    </div>
                    <div className="rounded-xl border border-blue-200 bg-blue-50 px-3 py-2">
                      <p className="truncate text-[10.5px] text-blue-700">{t("Budget target", "Target budget")}</p>
                      <p className="mt-0.5 text-[13px] font-bold tabular-nums text-blue-900">{fmtIDR(effectiveBudgetTarget)}</p>
                    </div>
                    <div className="rounded-xl border border-emerald-200 bg-emerald-50 px-3 py-2">
                      <p className="truncate text-[10.5px] text-emerald-700">{t("Estimasi total HPP · qty disesuaikan", "Estimated total COGS · adjusted qty")}</p>
                      <p className="mt-0.5 text-[13px] font-bold tabular-nums text-emerald-900">{fmtIDR(adjustedHPP)}</p>
                    </div>
                  </div>

                  <div className="rounded-xl border border-slate-200 px-3 py-2">
                    <div className="flex flex-wrap items-center gap-3 text-xs">
                      <span className="shrink-0 font-semibold text-slate-700">{t("Budget replenishment", "Replenishment budget")}</span>
                      <input
                        type="range"
                        min={0}
                        max={200}
                        step={1}
                        value={budgetPercent}
                        disabled={!canAdjustBudget}
                        onChange={(event) => {
                          setQuantityOverrides({});
                          setBudgetPercent(Number(event.target.value));
                        }}
                        aria-label={t("Atur budget replenishment", "Set the replenishment budget")}
                        aria-valuetext={fmtIDR(budgetTarget)}
                        className="h-2 min-w-28 flex-1 cursor-pointer accent-[#007AFF] disabled:cursor-not-allowed"
                      />
                      <span className="w-10 shrink-0 text-right font-bold tabular-nums text-[#007AFF]">{budgetPercent}%</span>
                    </div>
                    <div
                      className="mt-1 flex justify-between gap-2 text-[10px] text-slate-500"
                      title={t("100% = rekomendasi awal; budget dapat dinaikkan hingga 200%.", "100% = the initial recommendation; the budget can go up to 200%.")}
                    >
                      <span>Min. {fmtIDR(minimumBudget)}</span>
                      <span>{t("Rekomendasi (100%)", "Recommended (100%)")} {fmtIDR(budgetMaximum)}</span>
                      <span>{t("Maks. (200%)", "Max. (200%)")} {fmtIDR(budgetSliderMaximum)}</span>
                    </div>
                  </div>
                </div>

                {selectedOutOfStockQtyOneSkus.length > 0 && (
                  <div className="rounded-xl border border-rose-200 bg-rose-50/40 px-3 py-2">
                    <div className="flex flex-wrap items-center gap-3 text-xs">
                      <span className="shrink-0 font-semibold text-rose-700">{t("Qty khusus Habis · stok 0", "Qty for out-of-stock items")}</span>
                      <input
                        type="range"
                        min={0}
                        max={100}
                        step={1}
                        value={stockoutQtyPercent}
                        onChange={(event) => {
                          setQuantityOverrides({});
                          setStockoutQtyPercent(Number(event.target.value));
                        }}
                        aria-label={t("Naikkan kuantitas khusus produk Habis dengan stok 0", "Raise the quantity of out-of-stock products only")}
                        aria-valuetext={stockoutQtyRangeLabel}
                        className="h-2 min-w-28 flex-1 cursor-pointer accent-rose-600"
                      />
                      <span className="shrink-0 text-right font-bold tabular-nums text-rose-700">{stockoutQtyRangeLabel}</span>
                    </div>
                    <p className="mt-0.5 text-[10px] text-rose-700">{t(
                      "Slider hanya mengubah {n} SKU stok 0 dengan Qty Budget awal 1; SKU dengan rekomendasi lebih dari 1 tetap mengikuti Replenishment Qty.",
                      "The slider only changes the {n} out-of-stock SKUs that start at a budget qty of 1; SKUs recommended above 1 keep the replenishment qty.",
                      { n: selectedOutOfStockQtyOneSkus.length },
                    )}</p>
                  </div>
                )}

                <ul aria-label={t("Qty budget per SKU", "Budget qty per SKU")} className="grid gap-1 md:grid-cols-2 xl:grid-cols-3">
                  {selectedSkus.map((sku) => {
                    const qty = adjustedQuantities[sku.variant_id] ?? 0;
                    return (
                      <li
                        key={sku.variant_id}
                        className={cn(
                          "flex min-w-0 items-center gap-2 rounded-lg border px-2 py-1",
                          qty <= 0 ? "border-rose-300 bg-rose-50/70" : "border-slate-200 bg-white",
                        )}
                      >
                        {sku.image_url ? (
                          <button
                            type="button"
                            onClick={() => setBudgetImageIndex(Math.max(0, budgetGallery.findIndex((g) => g.variantId === sku.variant_id)))}
                            aria-label={t("Lihat gambar {name}", "View image of {name}", { name: sku.product_name })}
                            title={t("Lihat gambar", "View image")}
                            className="shrink-0 cursor-zoom-in rounded-lg transition hover:opacity-80 hover:ring-2 hover:ring-[#007AFF]/40 focus:outline-none focus-visible:ring-2 focus-visible:ring-[#007AFF]"
                          >
                            <ProductThumb src={sku.image_url} alt={sku.product_name} size={28} />
                          </button>
                        ) : (
                          <ProductThumb src={sku.image_url} alt={sku.product_name} size={28} />
                        )}
                        <div className="min-w-0 flex-1" title={`${sku.product_name} · ${sku.sku} · ${sku.variant_name || "Default"}`}>
                          <p className="truncate text-[11.5px] font-semibold text-slate-800">{sku.product_name}</p>
                          <p className="truncate text-[10px] text-slate-500">
                            {sku.available_stock <= 0 && (
                              <span className="mr-1 rounded bg-rose-100 px-1 py-px text-[9px] font-bold text-rose-600 uppercase">{t("Habis", "Out")}</span>
                            )}
                            {sku.variant_name || "Default"} · {t("Awal {n}", "Initial {n}", { n: getDefaultReplenishmentQty(sku) })} ·{" "}
                            <span className="font-semibold text-slate-700 tabular-nums">{fmtIDR(qty * Math.max(0, sku.unit_cost))}</span>
                          </p>
                        </div>
                        <div className="inline-flex shrink-0 items-center gap-1">
                          <button
                            type="button"
                            disabled={qty <= 1}
                            onClick={() => updateBudgetQuantity(sku, qty - 1)}
                            aria-label={`${t("Kurangi qty budget", "Decrease budget qty")} ${sku.product_name}`}
                            className="inline-flex h-7 w-7 items-center justify-center rounded-lg border border-slate-200 bg-white text-sm font-bold text-slate-700 hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-40"
                          >
                            −
                          </button>
                          <input
                            type="number"
                            min={1}
                            max={999999}
                            step={1}
                            value={qty}
                            onChange={(event) => updateBudgetQuantity(sku, event.target.value)}
                            aria-label={`${t("Qty budget untuk", "Budget qty for")} ${sku.product_name} ${sku.variant_name || "Default"}`}
                            aria-invalid={qty <= 0}
                            className={cn(
                              "h-7 w-14 rounded-lg border px-1.5 text-right text-xs font-bold tabular-nums text-slate-900 outline-none focus:border-[#007AFF]",
                              qty <= 0 ? "border-rose-400 bg-rose-50" : "border-slate-200",
                            )}
                          />
                          <button
                            type="button"
                            onClick={() => updateBudgetQuantity(sku, qty + 1)}
                            aria-label={`${t("Tambah qty budget", "Increase budget qty")} ${sku.product_name}`}
                            className="inline-flex h-7 w-7 items-center justify-center rounded-lg border border-slate-200 bg-white text-sm font-bold text-slate-700 hover:bg-slate-50"
                          >
                            +
                          </button>
                        </div>
                      </li>
                    );
                  })}
                </ul>

                <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 rounded-lg border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-bold text-slate-900">
                  <span>{t("Total ({n} SKU)", "Total ({n} SKUs)", { n: selectedSkus.length })}</span>
                  <span className="flex flex-wrap items-center gap-x-4 gap-y-1 tabular-nums">
                    <span className="font-semibold text-slate-600">
                      {t("Qty Awal", "Initial Qty")} {selectedTotalReplenishQty.toLocaleString("id-ID")}
                    </span>
                    <span className="text-[#007AFF]">
                      {t("Qty Budget", "Budget Qty")} {totalAdjustedQty.toLocaleString("id-ID")} unit
                    </span>
                    <span className="text-emerald-700">{fmtIDR(adjustedHPP)}</span>
                  </span>
                </div>

                {pdfError && <p id="pdf-export-error" role="alert" className="text-xs font-semibold text-rose-600">{pdfError}</p>}
              </div>

              <div className="flex flex-wrap items-center justify-end gap-2 rounded-b-2xl border-t border-slate-200 px-5 py-2.5">
                {zeroQtyCount > 0 && (
                  <p id="zero-qty-hint" role="status" className="mr-auto min-w-0 flex-1 basis-72 rounded-lg bg-rose-50 px-3 py-1.5 text-[11.5px] font-semibold text-rose-700">
                    {t(
                      "{n} SKU masih qty 0. Naikkan qty minimal 1 (tombol + atau ketik qty), atau naikkan budget, sebelum dikirim ke Procure.",
                      "{n} SKUs still have qty 0. Raise each to at least 1 (the + button or type a qty), or raise the budget, before sending to Procure.",
                      { n: zeroQtyCount.toLocaleString("id-ID") },
                    )}
                  </p>
                )}
                <button
                  type="button"
                  disabled={sendBulkMut.isPending || isExportingPdf}
                  onClick={() => setBudgetDialogOpen(false)}
                  className="rounded-xl border border-slate-200 px-4 py-2 text-xs font-semibold text-slate-600 hover:bg-slate-50 disabled:opacity-50"
                >
                  {t("Batal", "Cancel")}
                </button>
                <button
                  type="button"
                  disabled={isExportingPdf || pdfColumns.length === 0}
                  onClick={() => void downloadPDF(selectedSkus, adjustedQuantities)}
                  className="inline-flex items-center gap-1.5 rounded-xl border border-blue-200 bg-blue-50 px-4 py-2 text-xs font-semibold text-[#007AFF] hover:bg-blue-100 disabled:opacity-50"
                >
                  {isExportingPdf ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <FileDown className="h-3.5 w-3.5" />}
                  {t("Unduh PDF", "Download PDF")}
                </button>
                <button
                  type="button"
                  disabled={sendBulkMut.isPending || selectedSkus.length === 0 || zeroQtyCount > 0}
                  aria-describedby={zeroQtyCount > 0 ? "zero-qty-hint" : undefined}
                  title={zeroQtyCount > 0 ? t("Ada SKU dengan qty 0", "Some SKUs have qty 0") : undefined}
                  onClick={() => sendBulkMut.mutate({ ids: selectedSkus.map((sku) => sku.variant_id), quantities: adjustedQuantities })}
                  className="inline-flex items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 py-2 text-xs font-semibold text-white hover:bg-[#0066D6] disabled:cursor-not-allowed disabled:opacity-60"
                >
                  {sendBulkMut.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Send className="h-3.5 w-3.5" />}
                  {t("Kirim ke Procure", "Send to Procure")}
                </button>
              </div>
            </section>
          </div>
          {budgetImageIndex !== null && budgetGallery.length > 0 && (
            <ImageLightbox
              items={budgetGallery}
              start={budgetImageIndex}
              onClose={() => setBudgetImageIndex(null)}
              overlayClassName="z-[11100]"
            />
          )}
        </div>,
        document.body,
      )}

      {priorityStats.size > 0 && (
        <div>
          <div role="group" aria-label={t("Filter prioritas profit", "Profit priority filter")} className="grid gap-2 sm:grid-cols-2 xl:grid-cols-4">
            {PROFIT_PRIORITIES.map((p) => {
              const v = priorityStats.get(p.key);
              const on = priority === p.key;
              return (
                <button
                  key={p.key}
                  type="button"
                  aria-pressed={on}
                  disabled={!v}
                  title={priorityText(p, locale).hint}
                  onClick={() => {
                    setPriority(on ? "" : p.key);
                    setPage(1);
                  }}
                  className={cn(
                    "flex items-center justify-between gap-3 rounded-xl border px-3 py-2.5 text-left text-xs transition disabled:opacity-50",
                    on
                      ? "border-[#007AFF] bg-[#007AFF]/10"
                      : isDark
                        ? "border-slate-800 bg-slate-900/80 hover:bg-slate-800"
                        : "border-slate-200 bg-white hover:bg-slate-50",
                  )}
                >
                  <span>
                    <span className={cn("inline-block rounded-md px-2 py-0.5 text-[10.5px] font-bold", p.tone)}>{priorityText(p, locale).label}</span>
                    <span className="mt-1 block text-slate-500">{(v?.ids.length ?? 0).toLocaleString("id-ID")} SKU</span>
                  </span>
                  <span className="text-sm font-bold tabular-nums">{p.key === "UNKNOWN" ? "—" : fmtIDR(v?.impact ?? 0)}</span>
                </button>
              );
            })}
          </div>
          <p className="mt-1.5 text-[11px] text-slate-500">{profitImpactHelp(locale)}</p>
        </div>
      )}

      <div
        ref={productPickerRef}
        className={cn(
          "relative rounded-2xl border p-3 shadow-2xs",
          isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white",
        )}
      >
        <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
          <label htmlFor="reorder-product-search" className={cn("text-xs font-semibold", isDark ? "text-slate-200" : "text-slate-700")}>
            {t("Cari SKU & Filter Supplier", "Search SKU & Filter Supplier")}
          </label>
          <div className="flex flex-wrap items-center gap-2">
            <div ref={supplierPickerRef} className="relative w-[260px]">
              <Search className="pointer-events-none absolute top-2 left-2.5 h-3.5 w-3.5 text-slate-400" />
              <input
                type="text"
                role="combobox"
                aria-label={t("Filter berdasarkan supplier", "Filter by supplier")}
                aria-expanded={supplierPickerOpen}
                value={supplierPickerOpen ? supplierSearchQuery : activeSupplierOption ? activeSupplierOption.label : ""}
                onFocus={() => {
                  setSupplierSearchQuery("");
                  setSupplierPickerOpen(true);
                }}
                onChange={(event) => {
                  setSupplierSearchQuery(event.target.value);
                  setSupplierPickerOpen(true);
                }}
                placeholder={t("Semua Supplier ({n} SKU)", "All suppliers ({n} SKUs)", { n: allSortedSkus.length.toLocaleString("id-ID") })}
                className={cn(
                  "h-8 w-full rounded-lg border pr-7 pl-8 text-[11.5px] font-medium outline-none transition-colors",
                  isDark
                    ? "border-slate-700 bg-slate-950 text-slate-100 placeholder:text-slate-400 focus:border-[#007AFF]"
                    : "border-slate-200 bg-slate-50 text-slate-800 placeholder:text-slate-500 focus:border-[#007AFF] focus:bg-white",
                )}
              />
              {(supplierFilter || supplierSearchQuery) && (
                <button
                  type="button"
                  aria-label={t("Reset filter supplier", "Reset supplier filter")}
                  onClick={() => {
                    setSupplierFilter("");
                    setSupplierSearchQuery("");
                    setSupplierPickerOpen(false);
                    setPage(1);
                  }}
                  className="absolute top-1.5 right-1.5 rounded p-0.5 text-slate-400 hover:bg-slate-200/70 hover:text-slate-700 dark:hover:bg-slate-800 dark:hover:text-slate-200"
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              )}

              {supplierPickerOpen && (
                <div
                  role="listbox"
                  aria-label={t("Daftar supplier", "Supplier list")}
                  className={cn(
                    "absolute right-0 z-30 mt-1.5 max-h-72 w-80 overflow-y-auto rounded-xl border p-1.5 shadow-lg",
                    isDark ? "border-slate-700 bg-slate-900" : "border-slate-200 bg-white",
                  )}
                >
                  <button
                    type="button"
                    onClick={() => {
                      setSupplierFilter("");
                      setSupplierSearchQuery("");
                      setSupplierPickerOpen(false);
                      setPage(1);
                    }}
                    className={cn(
                      "flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-left text-[11.5px] transition-colors",
                      !supplierFilter
                        ? isDark
                          ? "bg-blue-950/60 font-semibold text-blue-300"
                          : "bg-blue-50 font-semibold text-[#007AFF]"
                        : isDark
                          ? "text-slate-200 hover:bg-slate-800"
                          : "text-slate-700 hover:bg-slate-50",
                    )}
                  >
                    <span>{t("Semua Supplier", "All suppliers")}</span>
                    <span className="text-[10.5px] text-slate-400 tabular-nums">
                      {allSortedSkus.length.toLocaleString("id-ID")} SKU
                    </span>
                  </button>

                  {matchingSupplierOptions.length === 0 ? (
                    <p className="px-2.5 py-3 text-center text-[11.5px] text-slate-400">
                      {t("Supplier tidak ditemukan.", "No supplier found.")}
                    </p>
                  ) : (
                    matchingSupplierOptions.map((opt) => {
                      const active = supplierFilter === opt.key;
                      return (
                        <button
                          key={opt.key}
                          type="button"
                          onClick={() => {
                            setSupplierFilter(opt.key);
                            setSupplierSearchQuery("");
                            setSupplierPickerOpen(false);
                            setPage(1);
                          }}
                          className={cn(
                            "mt-0.5 flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-left text-[11.5px] transition-colors",
                            active
                              ? isDark
                                ? "bg-blue-950/60 font-semibold text-blue-300"
                                : "bg-blue-50 font-semibold text-[#007AFF]"
                              : isDark
                                ? "text-slate-200 hover:bg-slate-800"
                                : "text-slate-700 hover:bg-slate-50",
                          )}
                        >
                          <div className="flex min-w-0 items-center gap-2">
                            <div className="flex shrink-0 -space-x-1.5">
                              {opt.images.length > 0 ? (
                                opt.images.map((src, idx) => (
                                  <ProductThumb
                                    key={`${opt.key}-img-${idx}`}
                                    src={src}
                                    alt={opt.label}
                                    size={24}
                                    className="ring-1 ring-white dark:ring-slate-900"
                                  />
                                ))
                              ) : (
                                <ProductThumb src={undefined} alt={opt.label} size={24} />
                              )}
                            </div>
                            <span className="truncate">{opt.label}</span>
                          </div>
                          <span className="shrink-0 text-[10.5px] text-slate-400 tabular-nums">
                            {opt.count.toLocaleString("id-ID")} SKU
                          </span>
                        </button>
                      );
                    })
                  )}

                  {supplierFilterOptions.unassignedCount > 0 &&
                    (!supplierSearchQuery.trim() ||
                      t("tanpa supplier", "no supplier").toLocaleLowerCase().includes(supplierSearchQuery.trim().toLocaleLowerCase())) && (
                      <button
                        type="button"
                        onClick={() => {
                          setSupplierFilter("__UNASSIGNED__");
                          setSupplierSearchQuery("");
                          setSupplierPickerOpen(false);
                          setPage(1);
                        }}
                        className={cn(
                          "mt-1 flex w-full items-center justify-between gap-2 border-t px-2.5 py-2 text-left text-[11.5px] transition-colors",
                          isDark ? "border-slate-800" : "border-slate-100",
                          supplierFilter === "__UNASSIGNED__"
                            ? isDark
                              ? "bg-blue-950/60 font-semibold text-blue-300"
                              : "bg-blue-50 font-semibold text-[#007AFF]"
                            : isDark
                              ? "text-slate-300 hover:bg-slate-800"
                              : "text-slate-600 hover:bg-slate-50",
                        )}
                      >
                        <div className="flex min-w-0 items-center gap-2">
                          <div className="flex shrink-0 -space-x-1.5">
                            {supplierFilterOptions.unassignedImages.length > 0 ? (
                              supplierFilterOptions.unassignedImages.map((src, idx) => (
                                <ProductThumb
                                  key={`unassigned-img-${idx}`}
                                  src={src}
                                  alt={t("Tanpa Supplier", "No supplier")}
                                  size={24}
                                  className="ring-1 ring-white dark:ring-slate-900"
                                />
                              ))
                            ) : (
                              <ProductThumb src={undefined} alt={t("Tanpa Supplier", "No supplier")} size={24} />
                            )}
                          </div>
                          <span className="truncate">{t("Tanpa Supplier", "No supplier")}</span>
                        </div>
                        <span className="shrink-0 text-[10.5px] text-slate-400 tabular-nums">
                          {supplierFilterOptions.unassignedCount.toLocaleString("id-ID")} SKU
                        </span>
                      </button>
                    )}
                </div>
              )}
            </div>
            {selectedProductOptions.length > 0 && (
              <button
                type="button"
                onClick={() => {
                  setFilteredProductKeys([]);
                  setPage(1);
                }}
                className="text-[11px] font-semibold text-[#007AFF] hover:underline"
              >
                {t("Tampilkan Semua Produk ({n} SKU)", "Show all products ({n} SKUs)", { n: allSortedSkus.length.toLocaleString("id-ID") })}
              </button>
            )}
          </div>
        </div>

        <div className="relative">
          <Search className="pointer-events-none absolute top-2.5 left-3 h-4 w-4 text-slate-400" />
          <input
            id="reorder-product-search"
            type="search"
            role="combobox"
            aria-label={t("Cari produk berdasarkan SKU, SKU Induk, atau nama produk", "Search products by SKU, parent SKU or product name")}
            aria-autocomplete="list"
            aria-expanded={productPickerOpen}
            aria-controls="reorder-product-options"
            value={productSearchQuery}
            onFocus={() => setProductPickerOpen(true)}
            onChange={(event) => {
              setProductSearchQuery(event.target.value);
              setProductPickerOpen(true);
            }}
            placeholder={t("Cari SKU, SKU Induk, atau nama produk...", "Search SKU, parent SKU or product name...")}
            className={cn(
              "h-10 w-full rounded-xl border py-2 pr-10 pl-10 text-xs outline-none focus:border-[#007AFF] focus:ring-2 focus:ring-[#007AFF]/10",
              isDark ? "border-slate-700 bg-slate-950 text-slate-100 placeholder:text-slate-500" : "border-slate-200 bg-slate-50 text-slate-800 placeholder:text-slate-400",
            )}
          />
          {productSearchQuery && (
            <button
              type="button"
              aria-label={t("Hapus pencarian produk", "Clear product search")}
              onClick={() => {
                setProductSearchQuery("");
                setProductPickerOpen(true);
              }}
              className="absolute top-2 right-2 rounded-md p-1 text-slate-400 hover:bg-slate-200/70 hover:text-slate-700 dark:hover:bg-slate-800 dark:hover:text-slate-200"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          )}

          {productPickerOpen && (
            <div
              id="reorder-product-options"
              role="listbox"
              aria-label={t("Hasil pencarian produk", "Product search results")}
              aria-multiselectable="true"
              className={cn(
                "absolute top-full right-0 left-0 z-50 mt-1.5 flex max-h-80 flex-col overflow-hidden rounded-xl border shadow-2xl",
                isDark ? "border-slate-700 bg-slate-900" : "border-slate-200 bg-white",
              )}
            >
              <div className="overflow-y-auto p-1.5">
                {matchingProductOptions.length === 0 ? (
                  <p className="px-3 py-4 text-center text-xs text-slate-500">{t("Produk tidak ditemukan.", "No product found.")}</p>
                ) : matchingProductOptions.map((option) => {
                  const isActiveFilter = filteredProductKeySet.has(option.key);
                  const selectedCount = option.variantIDs.filter((id) => selectedSet.has(id)).length;
                  return (
                    <button
                      key={option.key}
                      type="button"
                      role="option"
                      aria-selected={isActiveFilter}
                      onClick={() => {
                        toggleProductOption(option);
                        setProductPickerOpen(false);
                      }}
                      className={cn(
                        "flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left transition",
                        isDark ? "hover:bg-slate-800" : "hover:bg-slate-50",
                        isActiveFilter && (isDark ? "bg-blue-950/40" : "bg-blue-50/70"),
                      )}
                    >
                      <span className={cn(
                        "flex h-4 w-4 shrink-0 items-center justify-center rounded border",
                        isActiveFilter ? "border-[#007AFF] bg-[#007AFF] text-white" : isDark ? "border-slate-600" : "border-slate-300",
                      )}>
                        {isActiveFilter ? <Check className="h-3 w-3" /> : null}
                      </span>
                      <ProductThumb src={option.imageURL} alt={option.productName} size={38} />
                      <span className="min-w-0 flex-1">
                        <span className={cn("block truncate text-xs font-semibold", isDark ? "text-slate-100" : "text-slate-800")}>{option.productName}</span>
                        <span className="mt-0.5 block truncate text-[10px] text-slate-500">{t("SKU Induk", "Parent SKU")} · {option.parentSKU}</span>
                        <span className="mt-0.5 block text-[10px] text-slate-400">{t("{n} variasi", "{n} variants", { n: option.variantIDs.length })}
                          {isActiveFilter ? ` · ${t("Ditampilkan ({n} dipilih)", "Shown ({n} selected)", { n: selectedCount })}` : ""}</span>
                      </span>
                    </button>
                  );
                })}
              </div>
              <div className={cn(
                "flex items-center justify-between border-t px-3 py-1.5 text-[10.5px]",
                isDark ? "border-slate-800 bg-slate-950/70 text-slate-400" : "border-slate-100 bg-slate-50 text-slate-500",
              )}>
                <span>{t("Klik produk untuk menampilkan SKU-nya di tabel", "Click a product to show its SKUs in the table")}</span>
                <button
                  type="button"
                  onClick={() => setProductPickerOpen(false)}
                  className="font-semibold text-[#007AFF] hover:underline"
                >
                  {t("Tutup", "Close")}
                </button>
              </div>
            </div>
          )}
        </div>

        {selectedProductOptions.length > 0 ? (
          <div className="mt-2.5 flex flex-wrap items-center gap-1.5">
            <span className="text-[11px] font-semibold text-slate-500">{t("Filter aktif:", "Active filter:")}</span>
            {selectedProductOptions.map((option) => (
              <button
                key={option.key}
                type="button"
                title={`${t("Hapus filter", "Remove filter")} ${option.productName}`}
                onClick={() => removeFilteredProduct(option)}
                className={cn(
                  "inline-flex max-w-full items-center gap-1.5 rounded-full border px-2.5 py-1 text-[11px] font-semibold shadow-2xs transition",
                  isDark
                    ? "border-blue-500/50 bg-blue-950/70 text-blue-200 hover:bg-blue-900/70"
                    : "border-[#007AFF]/30 bg-[#007AFF] text-white hover:bg-[#0066D6]",
                )}
              >
                <span className="font-mono text-[10.5px] opacity-90">{option.parentSKU}</span>
                <span className="max-w-44 truncate">{option.productName}</span>
                <span className="opacity-85">({option.selectedCount}/{option.variantIDs.length})</span>
                <X className="h-3.5 w-3.5 shrink-0" />
              </button>
            ))}
          </div>
        ) : (
          <p className="mt-1.5 text-[10.5px] text-slate-500">
            {t("Pilih satu atau beberapa produk pada Cari SKU untuk menampilkan hanya SKU produk tersebut di tabel.", "Pick one or more products in Search SKU to show only their SKUs in the table.")}
          </p>
        )}
      </div>

      {/* Gmail-style All-Pages Selection Banner when current page is checked */}
      {allVisibleSelected && !allFilteredSelected && skus.length > visibleSkus.length && (
        <div
          className={cn(
            "flex flex-wrap items-center justify-between gap-2 rounded-xl border px-3.5 py-2 text-xs",
            isDark
              ? "border-blue-900/60 bg-blue-950/40 text-blue-200"
              : "border-blue-200 bg-blue-50/80 text-slate-700",
          )}
        >
          <span>
            {t("Seluruh", "All")} <strong>{visibleSkus.length} SKU</strong> {t("di halaman ini telah dipilih.", "on this page are selected.")}
          </span>
          <button
            type="button"
            onClick={selectAllFiltered}
            className="font-bold text-[#007AFF] hover:underline"
          >
            {t("Pilih seluruh {n} SKU di semua halaman", "Select all {n} SKUs on every page", { n: skus.length.toLocaleString("id-ID") })}
          </button>
        </div>
      )}

      <div
        className={cn(
          "overflow-hidden rounded-2xl border",
          isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
        )}
      >
        <div className={cn(
          "flex flex-wrap items-center justify-between gap-3 border-b px-4 py-3",
          isDark ? "border-slate-800 bg-slate-900" : "border-slate-100 bg-white",
        )}>
          <div>
            <h2 className={cn("text-sm font-bold", isDark ? "text-slate-100" : "text-slate-900")}>{t("Daftar Reorder Point", "Reorder Point List")}</h2>
            <p className="mt-0.5 text-[11px] text-slate-500">
              {t("Menampilkan {n} dari {total} SKU", "Showing {n} of {total} SKUs", {
                n: visibleSkus.length.toLocaleString("id-ID"),
                total: skus.length.toLocaleString("id-ID"),
              })}
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2 text-[10.5px]">
            <span className={cn("rounded-full px-2.5 py-1 font-semibold", isDark ? "bg-slate-800 text-slate-300" : "bg-slate-100 text-slate-600")}>
              {t("{d} hari data · {h} hari proyeksi", "{d} days of data · {h} days projected", { d: filter.days, h: filter.horizonDays })}
            </span>
            {selectedSkus.length > 0 && (
              <span className="rounded-full bg-blue-50 px-2.5 py-1 font-bold text-[#007AFF] dark:bg-blue-950/50 dark:text-blue-300">
                {selectedSkus.length.toLocaleString("id-ID")} SKU · {selectedTotalReplenishQty.toLocaleString("id-ID")} unit
              </span>
            )}
          </div>
        </div>
        <div className="stack-table">
          <table className="w-full table-fixed text-left text-[11.5px]">
            <thead
              className={cn(
                "border-b text-[10px] uppercase tracking-tight",
                isDark ? "border-slate-800 bg-slate-950/60 text-slate-400" : "border-slate-200 bg-slate-50 text-slate-500",
              )}
            >
              <tr>
                <th className="w-[40px] px-2.5 py-2.5 text-center">
                  <input
                    type="checkbox"
                    aria-label={t("Pilih semua di halaman ini", "Select all on this page")}
                    title={t("Pilih semua di halaman ini", "Select all on this page")}
                    checked={allVisibleSelected}
                    ref={(el) => {
                      if (el) el.indeterminate = someVisibleSelected && !allVisibleSelected;
                    }}
                    onChange={toggleVisiblePage}
                    className="h-3.5 w-3.5 cursor-pointer rounded border-slate-300 text-[#007AFF]"
                  />
                </th>
                <th className="w-[26%] px-2 py-2.5">{t("Produk / Variasi / PO", "Product / Variant / PO")}</th>
                <th className="w-[21%] px-2 py-2.5" title={profitImpactHelp(locale)}>{t("Prioritas Profit", "Profit Priority")}</th>
                <th className="w-[7%] px-1.5 py-2.5 text-right" title="Forecast Daily Demand">Demand</th>
                <th className="w-[6%] px-1.5 py-2.5 text-right" title="Supplier Lead Time">Lead</th>
                <th className="w-[6%] px-1.5 py-2.5 text-right" title="Recommended Safety Stock">Safety</th>
                <th className="w-[7%] px-1.5 py-2.5 text-right" title="Calculated Reorder Point">ROP</th>
                <th className="w-[7%] px-1.5 py-2.5 text-right" title="Projected Inventory Position">Proj. Pos</th>
                <th className="w-[8%] px-1.5 py-2.5 text-right" title="Recommended Replenishment Quantity">Replenish</th>
                <th className="w-[9%] px-2.5 py-2.5 text-right" title="Required Purchase Order Date">Order Date</th>
              </tr>
            </thead>
            <tbody className="divide-y" style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
              {visibleSkus.map((s) => {
                const parentKey = s.parent_sku?.trim().toLocaleLowerCase() ?? "";
                const linkGroup = supplierProductLinkGroups.get(parentKey);
                const rowLinks = visibleLinkOwnerIDs.has(s.variant_id) ? linkGroup?.urls ?? [] : [];
                return (
                  <tr
                    key={s.variant_id}
                    className={cn(
                      "transition-colors",
                      selectedSet.has(s.variant_id)
                        ? isDark ? "bg-blue-950/40 hover:bg-blue-950/60" : "bg-blue-50/80 hover:bg-blue-100/70"
                        : isDark ? "hover:bg-slate-800/40" : "hover:bg-slate-50",
                    )}
                  >
                    <td className="px-2.5 py-2 text-center align-top pt-3">
                      <input
                        type="checkbox"
                        checked={selectedSet.has(s.variant_id)}
                        onChange={() => toggleID(s.variant_id)}
                        className="h-3.5 w-3.5 cursor-pointer rounded border-slate-300 text-[#007AFF]"
                      />
                    </td>
                    <td className="cursor-pointer px-2 py-2 align-top" onClick={() => openSKUDrawer(s)}>
                      <div className="flex items-start gap-2">
                        <ProductThumb src={s.image_url} alt={s.product_name} size={36} className="mt-0.5" />
                        <div className="min-w-0 flex-1">
                          <div className="flex items-center gap-1">
                            <p className={cn("min-w-0 flex-1 truncate text-[11px] font-semibold", isDark ? "text-slate-100" : "text-slate-800")} title={s.product_name}>
                              {s.product_name}
                            </p>
                            {rowLinks.length === 1 && (() => {
                              const url = rowLinks[0];
                              const href = /^https?:\/\//i.test(url) ? url : `https://${url}`;
                              return (
                                <a
                                  href={href}
                                  target="_blank"
                                  rel="noopener noreferrer"
                                  title={`${t("Link produk supplier · grup SKU Induk", "Supplier product link · parent SKU group")} ${s.parent_sku || "—"}: ${url}`}
                                  aria-label={`${t("Buka link produk supplier grup SKU Induk", "Open the supplier product link of parent SKU group")} ${s.parent_sku || "—"}`}
                                  onClick={(event) => event.stopPropagation()}
                                  className="inline-flex h-4 w-4 shrink-0 items-center justify-center rounded text-[#007AFF] hover:bg-blue-500/10 dark:text-blue-400"
                                >
                                  <Link2 className="h-3 w-3 shrink-0" />
                                </a>
                              );
                            })()}
                          </div>
                          {rowLinks.length > 1 && (
                            <div className="mt-0.5 flex flex-wrap items-center gap-1">
                              {rowLinks.map((url, index) => {
                                const href = /^https?:\/\//i.test(url) ? url : `https://${url}`;
                                return (
                                  <a
                                    key={`${url}-${index}`}
                                    href={href}
                                    target="_blank"
                                    rel="noopener noreferrer"
                                    title={`${t("Link produk supplier · grup SKU Induk", "Supplier product link · parent SKU group")} ${s.parent_sku || "—"}: ${url}`}
                                    aria-label={`${t("Buka link produk supplier grup SKU Induk", "Open the supplier product link of parent SKU group")} ${s.parent_sku || "—"}, link ${index + 1}`}
                                    onClick={(event) => event.stopPropagation()}
                                    className="inline-flex items-center gap-0.5 rounded bg-blue-50 px-1 py-0.5 text-[9.5px] font-semibold text-[#007AFF] hover:bg-blue-100 dark:bg-blue-950/50 dark:text-blue-400"
                                  >
                                    <Link2 className="h-2.5 w-2.5 shrink-0" />
                                    <span>{index + 1}</span>
                                  </a>
                                );
                              })}
                            </div>
                          )}
                          <CopyableDemandValue label={t("Induk", "Parent")} value={s.parent_sku || ""} />
                          <CopyableDemandValue label="SKU" value={s.sku} />
                          <p className="truncate text-[10px] text-slate-500">
                            <span className="font-medium text-slate-600 dark:text-slate-300">{s.variant_name?.trim() || "Default"}</span>
                            {" · "}
                            {s.incoming_stock > 0 ? <span className="text-emerald-600 dark:text-emerald-400">PO +{s.incoming_stock}</span> : "PO 0"}
                          </p>
                        </div>
                      </div>
                    </td>
                    <td className="px-2 py-2 align-top">
                      <ProfitImpact
                        priority={s.profit_priority}
                        impact={s.profit_impact}
                        unitProfit={s.unit_profit}
                        marginPct={s.margin_pct}
                        returnOnHppPct={s.return_on_hpp_pct}
                        muted="text-slate-500"
                      />
                      <StockInfo sku={s} />
                    </td>
                    <td className="px-1.5 py-2 text-right align-middle tabular-nums">
                      <button
                        type="button"
                        onClick={(event) => {
                          event.stopPropagation();
                          setSalesDetailSku(s);
                        }}
                        title={t("Klik untuk melihat detail data penjualan & demand", "Click to see sales & demand details")}
                        className="inline-flex items-center justify-end rounded-md px-1.5 py-0.5 font-semibold text-[#007AFF] underline decoration-[#BAE6FD] underline-offset-2 transition hover:bg-blue-50 hover:decoration-[#007AFF] dark:text-blue-400 dark:hover:bg-blue-950/50"
                      >
                        {s.forecast_daily_demand.toFixed(2)}/{t("hr", "day")}
                      </button>
                    </td>
                    <td className="px-1.5 py-2 text-right align-middle tabular-nums">{s.supplier_lead_time_days}{t("h", "d")}</td>
                    <td className="px-1.5 py-2 text-right align-middle tabular-nums">{s.recommended_safety_stock}</td>
                    <td className="px-1.5 py-2 text-right align-middle font-bold tabular-nums">{s.calculated_reorder_point}</td>
                    <td className="px-1.5 py-2 text-right align-middle font-semibold tabular-nums">
                      {s.projected_inventory_position}
                    </td>
                    <td className="px-1.5 py-2 text-right align-middle tabular-nums">
                      {isReplenishmentNeeded(s) ? (
                        <span className="font-bold text-rose-600">+{getDefaultReplenishmentQty(s)}</span>
                      ) : (
                        s.available_stock <= 0 && s.incoming_stock > 0 ? (
                          // Narrow column (8%): stack on two short lines so it never
                          // spills into the Order Date column.
                          <span
                            className="inline-flex max-w-full flex-col items-end text-right leading-tight text-amber-600 dark:text-amber-400"
                            title={`${coveredLabel(s, en)} — ${t(
                              "stok kosong; kebutuhan sudah ditutup PO yang sedang berjalan. Pastikan PO tiba tepat waktu.",
                              "out of stock; the need is covered by an open PO. Make sure it arrives on time.",
                            )}`}
                          >
                            <span className="text-[11px] font-semibold tracking-tight">{t("Menunggu PO", "Awaiting PO")}</span>
                            <span className="text-[10px] font-medium opacity-90">
                              <span className="whitespace-nowrap">+{s.incoming_stock.toLocaleString("id-ID")}</span>
                              {formatEtaShort(s.incoming_eta, en) && (
                                <>
                                  {" · "}
                                  <span className="whitespace-nowrap">ETA {formatEtaShort(s.incoming_eta, en)}</span>
                                </>
                              )}
                            </span>
                          </span>
                        ) : (
                          <span className="text-emerald-600">{t("Cukup", "Sufficient")}</span>
                        )
                      )}
                    </td>
                    <td className="px-2.5 py-2 text-right align-middle font-mono text-[10.5px] tabular-nums">{s.required_purchase_date}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
        <PaginationFooter
          page={page}
          totalItems={skus.length}
          pageSize={pageSize}
          onPageChange={setPage}
          isDark={isDark}
        />
      </div>

      {/* Sent Replenishment Queue to PROViO Procure */}
      {(report.replenishment_queue ?? []).length > 0 && (
        <div
          className={cn(
            "rounded-2xl border p-4",
            isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
          )}
        >
          <h3 className="text-sm font-bold">{t("Riwayat Pengiriman Rekomendasi ke PROViO Procure", "Recommendations Sent to PROViO Procure")}</h3>
          <div className="mt-2.5 space-y-2 text-xs">
            {report.replenishment_queue.slice(0, 8).map((rq) => (
              <div
                key={rq.id}
                className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200/70 p-2.5 dark:border-slate-800"
              >
                <div>
                  <span className="font-mono font-bold text-[#007AFF]">{rq.recommendation_code}</span> ·{" "}
                  <strong>{rq.sku}</strong> ({rq.product_name})
                </div>
                <div className="tabular-nums">
                  Qty: <strong>+{rq.recommended_qty} unit</strong> · Est. {fmtIDR(rq.recommended_qty * rq.estimated_unit_cost)} · {t("Target Order", "Target order")}:{" "}
                  {rq.required_purchase_date} ·{" "}
                  <span className="rounded bg-blue-500/10 px-2 py-0.5 text-[10.5px] font-bold text-[#007AFF]">
                    {rq.status}
                  </span>
                </div>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

// ============================================================================
// Section 11: Safety Stock (4 Methods + Global Lead Time & Per-SKU Configuration)
// ============================================================================
function SafetyStockBody() {
  const { report, isDark } = useDemandEngine();
  const { t } = useLocale();
  const queryClient = useQueryClient();
  const [editing, setEditing] = useState<SKUDemandProfile | null>(null);
  const [method, setMethod] = useState("STATISTICAL");
  const [svcLevel, setSvcLevel] = useState(95);
  const [leadTime, setLeadTime] = useState(14);
  const [applyLeadTimeToAllFromModal, setApplyLeadTimeToAllFromModal] = useState(false);
  const [fixedUnits, setFixedUnits] = useState(20);
  const [dosDays, setDosDays] = useState(5);

  const [globalLeadTime, setGlobalLeadTime] = useState(14);
  const [overrideAllSkus, setOverrideAllSkus] = useState(true);

  const [msg, setMsg] = useState<string | null>(null);
  const [page, setPage] = useState(1);
  const [sortBy, setSortBy] = useState<"sku" | "current" | "recommended" | "lead">("sku");
  const pageSize = 20;

  useEffect(() => {
    if (report?.settings?.default_lead_time_days) {
      setGlobalLeadTime(report.settings.default_lead_time_days);
    }
  }, [report?.settings?.default_lead_time_days]);

  const bulkLeadTimeMut = useMutation({
    mutationFn: (vars: { days: number; overrideAll: boolean }) =>
      api("/demand/lead-time/bulk", {
        method: "PUT",
        body: {
          lead_time_days: vars.days,
          override_all: vars.overrideAll,
        },
      }),
    onSuccess: (_res, vars) => {
      const count = report?.skus?.length ?? 0;
      setMsg(
        vars.overrideAll
          ? `Lead Time ${vars.days} hari berhasil diterapkan seragam ke keseluruhan produk (${count.toLocaleString("id-ID")} SKU).`
          : `Default Lead Time keseluruhan produk berhasil diperbarui menjadi ${vars.days} hari.`,
      );
      queryClient.invalidateQueries({ queryKey: ["PROVIO-demand-report"] });
    },
    onError: (err) => setMsg(errorMessage(err)),
  });

  const saveMut = useMutation({
    mutationFn: async () => {
      if (!editing) throw new Error("No SKU");
      if (applyLeadTimeToAllFromModal) {
        await api("/demand/lead-time/bulk", {
          method: "PUT",
          body: {
            lead_time_days: leadTime,
            override_all: true,
          },
        });
      }
      return api("/demand/sku-configs", {
        method: "PUT",
        body: {
          variant_id: editing.variant_id,
          warehouse_id: editing.warehouse_id || "",
          safety_method: method,
          service_level_pct: svcLevel,
          lead_time_days: applyLeadTimeToAllFromModal ? undefined : leadTime,
          fixed_safety_units: fixedUnits,
          days_of_supply_safety: dosDays,
        },
      });
    },
    onSuccess: () => {
      setMsg(
        applyLeadTimeToAllFromModal
          ? `Lead Time ${leadTime} hari berhasil diterapkan ke keseluruhan produk & konfigurasi Safety Stock disimpan.`
          : "Konfigurasi Safety Stock per-SKU berhasil disimpan.",
      );
      setEditing(null);
      setApplyLeadTimeToAllFromModal(false);
      queryClient.invalidateQueries({ queryKey: ["PROVIO-demand-report"] });
    },
    onError: (err) => setMsg(errorMessage(err)),
  });

  if (!report) return null;
  const skus = [...(report.skus ?? [])].sort((a, b) => sortBy === "current" ? b.current_safety_stock - a.current_safety_stock : sortBy === "recommended" ? b.recommended_safety_stock - a.recommended_safety_stock : sortBy === "lead" ? b.supplier_lead_time_days - a.supplier_lead_time_days : a.sku.localeCompare(b.sku));

  return (
    <div className="space-y-4">
      {msg && (
        <div className="flex items-center justify-between rounded-xl border border-blue-200 bg-blue-50 p-3 text-xs font-semibold text-[#007AFF]">
          <span className="inline-flex items-center gap-2">
            <CheckCircle2 className="h-4 w-4 shrink-0" />
            {msg}
          </span>
          <button
            type="button"
            onClick={() => setMsg(null)}
            className="ml-3 text-[11px] font-bold text-slate-500 hover:text-slate-800"
          >
            Tutup
          </button>
        </div>
      )}

      {/* Pengaturan Lead Time Keseluruhan Produk */}
      <label className="flex items-center gap-2 text-xs font-semibold text-slate-600">Urutkan:
        <select value={sortBy} onChange={(e) => { setSortBy(e.target.value as typeof sortBy); setPage(1); }} className="rounded-lg border border-slate-200 bg-white px-2.5 py-1.5"><option value="sku">SKU A–Z</option><option value="current">Safety stock saat ini</option><option value="recommended">Safety stock rekomendasi</option><option value="lead">Lead time</option></select>
      </label>
      <div
        className={cn(
          "rounded-2xl border p-4",
          isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
        )}
      >
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="max-w-xl">
            <div className="flex items-center gap-2">
              <div className="flex h-8 w-8 items-center justify-center rounded-xl bg-[#007AFF]/10 text-[#007AFF]">
                <Clock className="h-4 w-4" />
              </div>
              <div>
                <h3 className="text-sm font-bold">Lead Time (Hari) — Keseluruhan Produk</h3>
                <p className="text-xs text-slate-500">
                  Atur waktu tunggu kedatangan barang (Supplier Lead Time) secara massal untuk seluruh{" "}
                  <strong>{skus.length.toLocaleString("id-ID")} SKU</strong> sekaligus.
                </p>
              </div>
            </div>

            <label
              className={cn(
                "mt-3 flex cursor-pointer items-start gap-2.5 rounded-xl border px-3 py-2.5 text-[12.5px] leading-snug font-medium transition",
                overrideAllSkus
                  ? "border-[#007AFF] bg-[#007AFF]/10 text-[#0F172A] dark:text-white"
                  : isDark
                    ? "border-slate-700 bg-slate-950/40 text-slate-200"
                    : "border-slate-200 bg-slate-50 text-slate-800",
              )}
            >
              <input
                type="checkbox"
                checked={overrideAllSkus}
                onChange={(e) => setOverrideAllSkus(e.target.checked)}
                className="mt-0.5 h-4 w-4 shrink-0 cursor-pointer rounded accent-[#007AFF]"
              />
              <span>
                {t(
                  "Seragamkan ke seluruh produk (reset override SKU & abaikan lead time PO historis)",
                  "Apply to every product (reset SKU overrides & ignore historical PO lead times)",
                )}
              </span>
            </label>
          </div>

          <div className="flex flex-wrap items-center gap-2.5">
            <div className="flex items-center gap-1 rounded-xl border border-slate-200/80 bg-slate-50/80 p-1 dark:border-slate-800 dark:bg-slate-950/50">
              {[3, 7, 14, 21, 30].map((preset) => (
                <button
                  key={preset}
                  type="button"
                  onClick={() => setGlobalLeadTime(preset)}
                  className={cn(
                    "rounded-lg px-2.5 py-1 text-[11.5px] font-bold transition",
                    globalLeadTime === preset
                      ? "bg-[#007AFF] text-white shadow-2xs"
                      : "text-slate-600 hover:bg-slate-200/60 dark:text-slate-300 dark:hover:bg-slate-800",
                  )}
                >
                  {preset}h
                </button>
              ))}
            </div>

            <div className="flex items-center gap-1.5">
              <input
                type="number"
                min={1}
                max={365}
                value={globalLeadTime}
                onChange={(e) => setGlobalLeadTime(Math.max(1, Math.min(365, Number(e.target.value) || 1)))}
                aria-label="Lead Time Keseluruhan Produk (Hari)"
                className={cn(
                  "h-9 w-20 rounded-xl border px-3 text-right text-xs font-bold tabular-nums focus:border-[#007AFF] focus:outline-none",
                  isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-300 bg-white text-slate-900",
                )}
              />
              <span className="text-xs font-semibold text-slate-500">Hari</span>
            </div>

            <button
              type="button"
              disabled={bulkLeadTimeMut.isPending}
              onClick={() => bulkLeadTimeMut.mutate({ days: globalLeadTime, overrideAll: overrideAllSkus })}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-xs font-semibold text-white shadow-xs transition hover:bg-[#0062CC] disabled:opacity-60"
            >
              {bulkLeadTimeMut.isPending ? (
                <Loader2 className="h-3.5 w-3.5 animate-spin" />
              ) : (
                <Save className="h-3.5 w-3.5" />
              )}
              Terapkan ke Seluruh Produk
            </button>
          </div>
        </div>
      </div>

      <div
        className={cn(
          "overflow-hidden rounded-2xl border",
          isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
        )}
      >
        <div className="border-b px-4 py-3" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
          <h3 className="text-sm font-bold">Safety Stock Optimization (4 Calculation Methods)</h3>
          <p className="text-xs text-slate-500">
            Mendukung <strong>FIXED</strong>, <strong>DAYS_OF_SUPPLY</strong>, <strong>DEMAND_VARIABILITY</strong>, dan <strong>STATISTICAL</strong> (distribusi gabungan variabilitas permintaan & lead time).
          </p>
        </div>
        <div className="stack-table overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead
              className={cn(
                "border-b text-[11px] uppercase",
                isDark ? "border-slate-800 bg-slate-950/60 text-slate-400" : "border-slate-200 bg-slate-50 text-slate-500",
              )}
            >
              <tr>
                <th className="px-3.5 py-2.5">Produk / Variasi / PO</th>
                <th className="px-3 py-2.5 text-right">Lead Time</th>
                <th className="px-3 py-2.5 text-right">Current Safety</th>
                <th className="px-3 py-2.5 text-right">Recommended Safety</th>
                <th className="px-3 py-2.5 text-right">Service Level</th>
                <th className="px-3 py-2.5">Method</th>
                <th className="px-3 py-2.5">Penjelasan Perhitungan</th>
                <th className="px-3.5 py-2.5 text-right">Atur</th>
              </tr>
            </thead>
            <tbody className="divide-y" style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
              {skus.slice((page - 1) * pageSize, page * pageSize).map((s) => (
                <tr key={s.variant_id} className={isDark ? "hover:bg-slate-800/40" : "hover:bg-slate-50"}>
                  <td className="max-w-[240px] px-3.5 py-2.5">
                    <div className="flex items-center gap-2"><ProductThumb src={s.image_url} alt={s.product_name} size={36} /><div className="min-w-0"><p className="font-mono font-bold text-[#007AFF]">{s.sku}</p><p className="truncate text-[11px] text-slate-500">{s.product_name}{s.variant_name ? ` · ${s.variant_name}` : ""}</p><p className="text-[10px] text-slate-500">{s.incoming_stock > 0 ? `PO berjalan · ${s.incoming_stock} unit masuk` : "Tidak ada PO masuk"}</p></div></div>
                  </td>
                  <td className="px-3 py-2.5 text-right font-semibold tabular-nums">
                    {s.supplier_lead_time_days} hari
                  </td>
                  <td className="px-3 py-2.5 text-right tabular-nums">{s.current_safety_stock} unit</td>
                  <td className="px-3 py-2.5 text-right font-bold text-[#007AFF] tabular-nums">
                    {s.recommended_safety_stock} unit
                  </td>
                  <td className="px-3 py-2.5 text-right font-semibold tabular-nums">
                    {s.service_level_pct.toFixed(1)}%
                  </td>
                  <td className="px-3 py-2.5">
                    <span className="rounded bg-blue-500/10 px-2 py-0.5 font-mono text-[10px] font-bold text-[#007AFF]">
                      {s.safety_stock_method}
                    </span>
                  </td>
                  <td className="max-w-sm px-3 py-2.5 text-[11px] text-slate-500">{s.safety_explanation}</td>
                  <td className="px-3.5 py-2.5 text-right">
                    <button
                      type="button"
                      onClick={() => {
                        setEditing(s);
                        setMethod(s.safety_stock_method);
                        setSvcLevel(s.service_level_pct);
                        setLeadTime(s.supplier_lead_time_days);
                        setApplyLeadTimeToAllFromModal(false);
                      }}
                      className="inline-flex items-center gap-1 rounded-lg border border-slate-300/70 px-2.5 py-1 text-[11px] font-semibold text-[#007AFF] hover:bg-blue-50"
                    >
                      <Sliders className="h-3 w-3" /> Konfigurasi
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <PaginationFooter
          page={page}
          totalItems={skus.length}
          pageSize={pageSize}
          onPageChange={setPage}
          isDark={isDark}
        />
      </div>

      {editing && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4" onClick={() => setEditing(null)}>
          <div
            onClick={(e) => e.stopPropagation()}
            className={cn(
              "w-full max-w-md rounded-2xl border p-5 shadow-2xl",
              isDark ? "border-slate-800 bg-slate-900 text-white" : "border-slate-200 bg-white text-slate-900",
            )}
          >
            <h3 className="text-base font-bold">Konfigurasi Safety Stock — {editing.sku}</h3>
            <p className="text-xs text-slate-500">{editing.product_name}</p>

            <div className="mt-4 space-y-3 text-xs">
              <div>
                <label className="mb-1 block font-semibold">Metode Perhitungan</label>
                <select
                  value={method}
                  onChange={(e) => setMethod(e.target.value)}
                  className="w-full rounded-lg border border-slate-300 bg-transparent px-2.5 py-1.5"
                >
                  <option value="STATISTICAL">STATISTICAL (Gabungan Demand & Lead Time)</option>
                  <option value="DEMAND_VARIABILITY">DEMAND_VARIABILITY (Z × σ_d × √LT)</option>
                  <option value="DAYS_OF_SUPPLY">DAYS_OF_SUPPLY (Demand × Hari Buffer)</option>
                  <option value="FIXED">FIXED (Nilai Tetap)</option>
                </select>
              </div>
              <div className="grid grid-cols-2 gap-2.5">
                <div>
                  <label className="mb-1 block font-semibold">Service Level (%)</label>
                  <input
                    type="number"
                    min={80}
                    max={99.9}
                    step={0.5}
                    value={svcLevel}
                    onChange={(e) => setSvcLevel(Number(e.target.value))}
                    className="w-full rounded-lg border border-slate-300 bg-transparent px-2.5 py-1.5"
                  />
                </div>
                <div>
                  <label className="mb-1 block font-semibold">Lead Time (Hari)</label>
                  <input
                    type="number"
                    min={1}
                    max={365}
                    value={leadTime}
                    onChange={(e) => setLeadTime(Math.max(1, Math.min(365, Number(e.target.value) || 1)))}
                    className="w-full rounded-lg border border-slate-300 bg-transparent px-2.5 py-1.5"
                  />
                </div>
                <div className="col-span-2">
                  <label className="inline-flex cursor-pointer items-center gap-2 rounded-lg border border-slate-200/80 bg-slate-50/70 px-3 py-2 text-[11.5px] font-medium dark:border-slate-800 dark:bg-slate-950/50">
                    <input
                      type="checkbox"
                      checked={applyLeadTimeToAllFromModal}
                      onChange={(e) => setApplyLeadTimeToAllFromModal(e.target.checked)}
                      className="h-3.5 w-3.5 rounded border-slate-300 text-[#007AFF]"
                    />
                    <span>Terapkan Lead Time ({leadTime} hari) ini untuk keseluruhan produk</span>
                  </label>
                </div>
                {method === "FIXED" && (
                  <div className="col-span-2">
                    <label className="mb-1 block font-semibold">Fixed Safety Stock (Unit)</label>
                    <input
                      type="number"
                      min={0}
                      value={fixedUnits}
                      onChange={(e) => setFixedUnits(Number(e.target.value))}
                      className="w-full rounded-lg border border-slate-300 bg-transparent px-2.5 py-1.5"
                    />
                  </div>
                )}
                {method === "DAYS_OF_SUPPLY" && (
                  <div className="col-span-2">
                    <label className="mb-1 block font-semibold">Days of Supply Buffer (Hari)</label>
                    <input
                      type="number"
                      min={1}
                      value={dosDays}
                      onChange={(e) => setDosDays(Number(e.target.value))}
                      className="w-full rounded-lg border border-slate-300 bg-transparent px-2.5 py-1.5"
                    />
                  </div>
                )}
              </div>
            </div>

            <div className="mt-5 flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setEditing(null)}
                className="rounded-xl border border-slate-300 px-3.5 py-1.5 text-xs font-semibold"
              >
                Batal
              </button>
              <button
                type="button"
                disabled={saveMut.isPending}
                onClick={() => saveMut.mutate()}
                className="inline-flex items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 py-1.5 text-xs font-semibold text-white"
              >
                <Save className="h-3.5 w-3.5" /> Simpan SKU Config
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

function CopyableDemandValue({ label, value }: { label: string; value: string }) {
  const { t } = useLocale();
  const [copied, setCopied] = useState(false);
  const available = value.length > 0;

  return (
    <button
      type="button"
      disabled={!available}
      title={available ? `${t("Salin", "Copy")} ${label}: ${value}` : `${label} ${t("tidak tersedia", "not available")}`}
      aria-label={available ? `${t("Salin", "Copy")} ${label} ${value}` : `${label} ${t("tidak tersedia", "not available")}`}
      onClick={(event) => {
        event.stopPropagation();
        if (!available) return;
        void navigator.clipboard.writeText(value).then(() => setCopied(true)).catch(() => setCopied(false));
      }}
      className="flex max-w-full items-center gap-1 text-left font-mono text-[10px] text-slate-600 hover:text-[#007AFF] disabled:cursor-default disabled:text-slate-400 dark:text-slate-400 dark:hover:text-blue-400"
    >
      <span className="shrink-0 font-sans font-semibold">{label}:</span>
      <span className="truncate">{available ? value : "—"}</span>
      {available && (copied ? <Check className="h-3 w-3 shrink-0 text-emerald-600" /> : <Copy className="h-3 w-3 shrink-0 opacity-60" />)}
    </button>
  );
}

export function StockCoverageView() {
  const { t } = useLocale();
  return (
    <DemandShell
      title="Stock Coverage"
      breadcrumb="Stock Coverage"
      description={t(
        "Berapa hari stok siap jual bertahan (stok tersedia ÷ prediksi harian), terpisah dari PO yang belum tiba.",
        "How many days sellable stock lasts (available stock ÷ daily forecast), kept apart from POs not yet received.",
      )}
    >
      <StockCoverageBody />
    </DemandShell>
  );
}

export function StockoutPredictionView() {
  const { t } = useLocale();
  return (
    <DemandShell
      title="Stockout Prediction"
      breadcrumb="Stockout Prediction"
      description={t(
        "Perkiraan tanggal stok habis per SKU (kritis, tinggi, sedang, rendah) beserta rekomendasi tindak lanjutnya.",
        "Estimated stockout date per SKU (critical, high, medium, low) with the recommended next step.",
      )}
    >
      <StockoutPredictionBody />
    </DemandShell>
  );
}

export function ReorderPointView() {
  const { t } = useLocale();
  return (
    <DemandShell
      title="Reorder Point & Replenishment"
      breadcrumb="Reorder Point"
      description={t(
        "Perhitungan titik pemesanan ulang berbasis Lead Time Supplier & Safety Stock, terhubung ke PROViO Procure.",
        "Reorder point calculation based on supplier lead time & safety stock, connected to PROViO Procure.",
      )}
    >
      <ReorderPointBody />
    </DemandShell>
  );
}

export function SafetyStockView() {
  return (
    <DemandShell
      title="Safety Stock"
      breadcrumb="Safety Stock"
      description="Penentuan stok pengaman per SKU & warehouse untuk mengantisipasi fluktuasi permintaan iklan dan variasi lead time."
    >
      <SafetyStockBody />
    </DemandShell>
  );
}

/**
 * Stock of a SKU under its profit priority, judged against the supplier lead time: stock
 * that runs out before a new order can arrive is not safe, however many days it lasts.
 */
function StockInfo({
  sku: s,
}: {
  sku: {
    available_stock: number;
    on_hand_stock: number;
    reserved_stock: number;
    incoming_stock: number;
    stock_coverage_days: number;
    forecast_daily_demand: number;
    supplier_lead_time_days: number;
    recommended_safety_stock: number;
  };
}) {
  const { t } = useLocale();
  const daily = s.forecast_daily_demand;
  const lead = s.supplier_lead_time_days;
  const days = s.stock_coverage_days;
  const safetyDays = daily > 0 ? s.recommended_safety_stock / daily : 0;
  const withPO = daily > 0 ? (s.available_stock + s.incoming_stock) / daily : Infinity;
  let label: string;
  let tone: string;
  let extra = "";
  if (s.available_stock <= 0) {
    label = t("Habis", "Out of stock");
    tone = "bg-rose-500/15 text-rose-600";
  } else if (daily > 0 && days < lead) {
    if (s.incoming_stock > 0 && withPO >= lead) {
      label = t("Menunggu PO", "Awaiting PO");
      tone = "bg-amber-500/15 text-amber-700";
      extra = t("PO {n} unit menutup lead time", "PO of {n} units covers the lead time", { n: s.incoming_stock });
    } else {
      label = t("Habis sebelum barang datang", "Runs out before stock arrives");
      tone = "bg-rose-500/15 text-rose-600";
      extra = t("kosong ±{n} hari", "empty for ±{n} days", { n: Math.ceil(lead - (s.incoming_stock > 0 ? withPO : days)) });
    }
  } else if (daily > 0 && days < lead + safetyDays) {
    label = t("Pesan sekarang", "Order now");
    tone = "bg-amber-500/15 text-amber-700";
  } else {
    label = t("Aman", "Safe");
    tone = "bg-emerald-500/15 text-emerald-700";
  }
  const cover = days > 0 && days < 999 ? t("cukup {n} hari", "lasts {n} days", { n: Math.round(days) }) : "";
  return (
    <div
      className="mt-1 text-[10px] leading-snug tabular-nums text-slate-500"
      title={t(
        "Stok fisik {onHand}, dipesan {reserved}, tersedia {available}{po} · lead time {lead} hari, safety stock {safety} unit",
        "On hand {onHand}, reserved {reserved}, available {available}{po} · lead time {lead} days, safety stock {safety} units",
        {
          onHand: s.on_hand_stock,
          reserved: s.reserved_stock,
          available: s.available_stock,
          po: s.incoming_stock > 0 ? `, ${t("PO masuk", "incoming PO")} ${s.incoming_stock}` : "",
          lead,
          safety: s.recommended_safety_stock,
        },
      )}
    >
      <div className="flex flex-wrap items-center gap-1.5">
        <span className={cn("inline-block rounded px-1.5 py-0.5 font-bold", tone)}>{label}</span>
        <span>
          {t("Stok", "Stock")} {s.available_stock}
          {cover && ` · ${cover}`}
        </span>
      </div>
      {extra && <p className={cn("mt-0.5", tone.includes("rose") ? "text-rose-600" : "text-amber-700")}>{extra}</p>}
    </div>
  );
}
