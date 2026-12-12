// ProfitOS rows rebuilt from PROViO Finance (GET /api/v1/finance/product-costs): the
// deductions Shopee actually made, ads with PPN and Cost Management, then scored the way
// ProfitOS scores (services/api/internal/insight/repository/profitos_repo.go) so the score
// and the segments follow the actual profit. Shared by Product Profitability, Performance
// Segmentation and Product Portfolio.

/** /finance figures of one product or variant. */
export type FinanceCost = {
  key: string;
  product_name: string;
  sku: string;
  variation?: string;
  orders: number;
  units: number;
  gross_sales: number;
  discount: number;
  refund: number;
  net_sales: number;
  cogs: number;
  missing_hpp: boolean;
  fees: {
    commission: number;
    service: number;
    transaction: number;
    shipping: number;
    return_shipping: number;
    affiliate: number;
    program: number;
    processing: number;
    tax: number;
    voucher: number;
    other: number;
    total: number;
  };
  ads: number;
  ads_tax: number;
  per_order: number;
  fixed: number;
  profit: number;
  margin_pct: number;
  unsettled: number;
};

/** Ads are paid with 11% PPN on top of what Shopee reports. */
export const PPN = 1.11;

/** The name as ProfitOS and the product costs group it: no [tags], letters and digits. */
export const productKey = (name: string) => name.replace(/\s*\[[^\]]+\]/g, "").replace(/[^a-zA-Z0-9]/g, "").toLowerCase();

/** Key of a variant: as ProfitOS SKU performance groups it (SKU, else variation name). */
export const variantKey = (productName: string, sku: string) => `${productKey(productName)}|${sku}`;

/**
 * The /finance figures of the period by key, or null without Finance access (the page
 * then keeps the ProfitOS estimate). qs carries from, to and basis.
 */
export async function fetchFinanceCosts(
  authFetch: (url: string) => Promise<Response>,
  qs: URLSearchParams,
  level: "product" | "variant" = "product",
): Promise<Map<string, FinanceCost> | null> {
  const q = new URLSearchParams(qs);
  q.delete("status");
  if (level === "variant") q.set("level", "variant");
  try {
    const res = await authFetch(`/api/v1/finance/product-costs?${q}`);
    if (!res.ok) return null;
    const body: { items: FinanceCost[] } = await res.json();
    return new Map((body.items ?? []).map((i) => [i.key, i]));
  } catch {
    return null;
  }
}

/** The figures of a ProfitOS row taken from /finance. */
export function financeFigures(c: FinanceCost) {
  const total = c.cogs + c.fees.total + c.ads + c.per_order + c.fixed;
  const adsShopee = c.ads / PPN;
  const beforeAds = c.net_sales > 0 ? (c.profit + c.ads) / c.net_sales : 0;
  return {
    revenue: c.net_sales,
    total_qty: c.units,
    freq: c.orders,
    cogs_cost: c.cogs,
    harga_satuan_cogs: c.units > 0 ? c.cogs / c.units : 0,
    cogs_estimated: c.missing_hpp,
    ad_cost: c.ads,
    total_cost: total,
    profit: c.profit,
    margin_pct: c.margin_pct,
    roi: total > 0 ? (c.profit / total) * 100 : 0,
    return_on_cogs: c.cogs > 0 ? (c.profit / c.cogs) * 100 : 0,
    roas_real: adsShopee > 0 ? c.net_sales / adsShopee : 0,
    roas_impas: beforeAds > 0 ? PPN / beforeAds : 0,
  };
}

type Scored = {
  revenue: number;
  profit: number;
  margin_pct: number;
  ad_cost: number;
  total_cost: number;
  roas_real: number;
  roas_impas: number;
  performa_score: number;
  kinerja_produk: string;
  kinerja_iklan?: string;
  contribution_pct?: number;
};

/**
 * Scores the rows as ProfitOS does: score = RFM × 0.4 + profit engine × 0.6, the segment
 * by rank of the score (a loss is always low), the ad efficiency by ROAS against break-even.
 * rfm (0–1) and stability are the parts of the score that do not depend on the costs.
 */
export function rescore<T extends Scored>(rows: T[], rfm: (p: T) => number, stability: (p: T) => number): T[] {
  const sumProfit = rows.reduce((s, p) => s + p.profit, 0);
  for (const p of rows) {
    const adsEff = p.total_cost > 0 ? 1 - p.ad_cost / p.total_cost : 1;
    const costEff = p.revenue > 0 ? 1 - p.total_cost / p.revenue : 0;
    const contrib = sumProfit > 0 ? p.profit / sumProfit : 0;
    const engine = 1 / (1 + Math.exp(-((p.margin_pct / 100) * 0.35 + adsEff * 0.2 + costEff * 0.15 + contrib * 0.15 + (stability(p) || 0) * 0.15)));
    p.performa_score = Math.round(((rfm(p) || 0) * 0.4 + engine * 0.6) * 10000) / 100;
    p.contribution_pct = contrib * 100;
    if (p.ad_cost <= 0) p.kinerja_iklan = "Organik";
    else {
      const ratio = p.roas_impas > 0 ? p.roas_real / p.roas_impas : 0;
      p.kinerja_iklan = ratio >= 4 ? "Sangat Efisien" : ratio >= 3 ? "Efisien" : ratio >= 2 ? "Cukup" : ratio >= 1 ? "Evaluasi" : "Buruk";
    }
  }
  const ranked = [...rows].sort((a, b) => a.performa_score - b.performa_score);
  ranked.forEach((p, i) => {
    const rank = ranked.length > 1 ? i / (ranked.length - 1) : 1;
    p.kinerja_produk =
      p.profit < 0
        ? "Performa Rendah"
        : rank >= 0.9
          ? "Produk Unggulan"
          : rank >= 0.75
            ? "Produk Terlaris"
            : rank >= 0.55
              ? "Produk Favorit"
              : rank >= 0.3
                ? "Produk Stabil"
                : rank >= 0.1
                  ? "Pergerakan Lambat"
                  : "Performa Rendah";
  });
  return rows;
}

/** RFM part of the score from a ProfitOS rfm_label "r-f-m" (each 0–1). */
export function rfmOfLabel(label: string | undefined): number {
  const [r = 0, f = 0, m = 0] = (label || "").split("-").map(Number);
  return (r || 0) * 0.3 + (f || 0) * 0.3 + (m || 0) * 0.4;
}
