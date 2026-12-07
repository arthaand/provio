export type CostMethod = "AVERAGE" | "LAST_PURCHASE" | "MANUAL";

export type CostSettings = { method: CostMethod; include_tax: boolean; include_shipping: boolean };

export type CostRow = {
  variant_id: string;
  sku: string;
  parent_sku: string;
  product_name: string;
  variant_name: string;
  image_url: string;
  category: string;
  on_hand: number;
  cost: number;
  cost_source: string;
  cost_updated_at: string | null;
  selling_price: number;
  margin_pct: number | null;
  stock_value: number;
  last_purchase_cost: number | null;
  last_purchase_at: string | null;
  last_supplier: string;
  last_grn: string;
};

export type CostSummary = {
  total_skus: number;
  with_cost: number;
  missing_cost: number;
  missing_with_stock: number;
  inventory_value: number;
  changed_last_30d: number;
};

export type CostPage = { items: CostRow[]; total: number; summary: CostSummary; categories: string[] };

export type CostUpdateResult = { updated: number; unchanged: number; not_found: string[] };

export type ApplyAllResult = CostUpdateResult & { product_name: string; variants: number };

export type CostHistoryRow = {
  id: string;
  variant_id: string;
  sku: string;
  product_name: string;
  old_cost: number;
  new_cost: number;
  source: string;
  reference_type: string;
  reference_id: string;
  qty: number | null;
  unit_purchase_cost: number | null;
  stock_before: number | null;
  note: string;
  actor: string;
  created_at: string;
};

export const SOURCE_LABEL: Record<string, string> = {
  MANUAL: "Manual",
  IMPORT: "Impor",
  GRN_AVERAGE: "GRN · rata-rata",
  GRN_LAST: "GRN · harga terakhir",
  LANDED_COST: "Biaya tambahan PO",
  LAST_PURCHASE: "Harga beli terakhir",
};

export const METHOD_LABEL: Record<CostMethod, string> = {
  AVERAGE: "Rata-rata tertimbang (moving average)",
  LAST_PURCHASE: "Harga beli terakhir",
  MANUAL: "Manual saja",
};

export function rupiah(n: number): string {
  return new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 }).format(n);
}

export function dateTime(iso: string | null): string {
  if (!iso) return "—";
  return new Date(iso).toLocaleString("id-ID", { dateStyle: "medium", timeStyle: "short" });
}

/**
 * Parses an amount typed or pasted the Indonesian way: "Rp 12.500",
 * "12.500,50", "12500", "12,500.50". Returns null when it is not a number.
 */
export function parseAmount(raw: string): number | null {
  let s = raw.replace(/rp/gi, "").replace(/\s/g, "");
  if (!s) return null;
  const hasDot = s.includes(".");
  const hasComma = s.includes(",");
  if (hasDot && hasComma) {
    // The last separator is the decimal one.
    s = s.lastIndexOf(",") > s.lastIndexOf(".") ? s.replace(/\./g, "").replace(",", ".") : s.replace(/,/g, "");
  } else if (hasDot) {
    if (/^\d{1,3}(\.\d{3})+$/.test(s)) s = s.replace(/\./g, "");
  } else if (hasComma) {
    s = /^\d{1,3}(,\d{3})+$/.test(s) ? s.replace(/,/g, "") : s.replace(",", ".");
  }
  if (!/^\d+(\.\d+)?$/.test(s)) return null;
  const n = Number(s);
  return Number.isFinite(n) ? Math.round(n * 100) / 100 : null;
}
