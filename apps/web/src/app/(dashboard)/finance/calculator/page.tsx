"use client";

import {
  AlertTriangle,
  ArrowRight,
  Calculator,
  CheckCircle2,
  ChevronLeft,
  ChevronRight,
  Coins,
  Layers,
  Package,
  Search,
  Sparkles,
  Store,
  Target,
  TrendingUp,
  Upload,
  Wand2,
  X,
} from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { useAuth } from "@/features/insight/auth-context";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn, formatNumber } from "@/lib/utils/format";

type ProductCostRow = {
  id: number | string;
  name: string;
  parent_sku?: string;
  variation_sku?: string;
  cogs: number;
  admin_fee_pct: number;
  promo_service_fee_pct: number;
  free_shipping_service_fee_pct: number;
};

type ScenarioKey = "base" | "optimis" | "pesimis";

/** Rates of the last 30 days from PROViO Finance (GET /api/v1/finance/calculator-defaults). */
type CalcRates = {
  commission: number;
  service: number;
  transaction: number;
  affiliate: number;
  program: number;
  tax: number;
  voucher: number;
  other: number;
  processing_per_order: number;
  shipping_per_order: number;
  return_shipping_per_order: number;
  units_per_order: number;
  roas: number;
  price: number;
  units: number;
  hpp: number;
};
type CalcDefaults = {
  from: string;
  to: string;
  store: CalcRates;
  product: CalcRates | null;
  costs: { per_order: number; percentage: number; fixed_per_month: number; units_per_month: number; orders_per_month: number };
  ppn: number;
};

/** Everything a sale is charged with, as PROViO Finance charges an order. Percentages are 0–100. */
type FinanceModel = {
  commission: number;
  service: number;
  transaction: number;
  affiliate: number;
  program: number;
  tax: number;
  voucher: number;
  other: number;
  processing: number; // Shopee, per order
  shipping: number; // shipping the seller bears, per order
  returnShipping: number; // per order
  roas: number; // ROAS as Shopee shows it (before PPN), 0 = no ads
  opsPerOrder: number; // Cost Management per order
  opsPct: number; // Cost Management % of net sales
  fixedPerMonth: number; // fixed costs and posted expenses per month
  unitsPerMonth: number; // units sold per month, to share the fixed costs
};

const PPN = 0.11; // on ad spend

const pct = (m: FinanceModel) => (m.commission + m.service + m.transaction + m.affiliate + m.program + m.tax + m.voucher + m.other) / 100;
const perOrderFees = (m: FinanceModel) => m.processing + m.shipping + m.returnShipping;

/**
 * Profit of selling `units` at `price` (net sales per unit) with `hpp` per unit, orders of
 * `unitsPerOrder`: net sales − HPP − Shopee deductions − ads with PPN − Cost Management −
 * share of the fixed costs. Same as /finance (services/api/internal/finance/calculator_test.go).
 */
function financeCalc(m: FinanceModel, price: number, hpp: number, units: number, unitsPerOrder: number) {
  const revenue = price * units;
  const orders = units / Math.max(1, unitsPerOrder);
  const feesPct = revenue * pct(m);
  const feesOrder = orders * perOrderFees(m);
  const marketplace = feesPct + feesOrder;
  const adsNet = m.roas > 0 ? revenue / m.roas : 0;
  const ads = adsNet * (1 + PPN);
  const opsOrder = orders * m.opsPerOrder;
  const opsPct = revenue * (m.opsPct / 100);
  const fixed = m.unitsPerMonth > 0 ? (m.fixedPerMonth / m.unitsPerMonth) * units : 0;
  const cogs = hpp * units;
  const total = cogs + marketplace + ads + opsOrder + opsPct + fixed;
  const profit = revenue - total;
  return {
    revenue,
    orders,
    cogs,
    marketplace,
    commission: revenue * (m.commission / 100),
    service: revenue * (m.service / 100),
    transaction: revenue * (m.transaction / 100),
    affiliate: revenue * (m.affiliate / 100),
    program: revenue * (m.program / 100),
    tax: revenue * (m.tax / 100),
    voucher: revenue * (m.voucher / 100),
    other: revenue * (m.other / 100),
    processing: orders * m.processing,
    shipping: orders * m.shipping,
    returnShipping: orders * m.returnShipping,
    ads,
    adsTax: adsNet * PPN,
    opsOrder,
    opsPct,
    fixed,
    total,
    profit,
    margin: revenue > 0 ? (profit / revenue) * 100 : 0,
    roi: total > 0 ? (profit / total) * 100 : 0,
  };
}

/** Lowest net price per unit that leaves `margin`% after every cost (ads follow the price at the same ROAS). */
function priceForMargin(m: FinanceModel, hpp: number, unitsPerOrder: number, margin: number) {
  const perUnit = hpp + (perOrderFees(m) + m.opsPerOrder) / Math.max(1, unitsPerOrder) + (m.unitsPerMonth > 0 ? m.fixedPerMonth / m.unitsPerMonth : 0);
  const share = 1 - pct(m) - m.opsPct / 100 - (m.roas > 0 ? (1 + PPN) / m.roas : 0) - margin / 100;
  return share > 0 ? Math.ceil(perUnit / share) : 0;
}

/** ROAS (as Shopee shows it) at which the profit is zero. */
function breakEvenROAS(m: FinanceModel, price: number, hpp: number, unitsPerOrder: number) {
  if (price <= 0) return 0;
  const perUnit = hpp + (perOrderFees(m) + m.opsPerOrder) / Math.max(1, unitsPerOrder) + (m.unitsPerMonth > 0 ? m.fixedPerMonth / m.unitsPerMonth : 0);
  const left = 1 - pct(m) - m.opsPct / 100 - perUnit / price;
  return left > 0 ? (1 + PPN) / left : 0;
}

const EMPTY_MODEL: FinanceModel = {
  commission: 0,
  service: 0,
  transaction: 0,
  affiliate: 0,
  program: 0,
  tax: 0,
  voucher: 0,
  other: 0,
  processing: 0,
  shipping: 0,
  returnShipping: 0,
  roas: 0,
  opsPerOrder: 0,
  opsPct: 0,
  fixedPerMonth: 0,
  unitsPerMonth: 0,
};

const r2 = (v: number) => Math.round(v * 100) / 100;

/** The marketplace fees of a sale under the names /finance gives them (finance/page.tsx orderFees). */
function marketplaceLines(c: ReturnType<typeof financeCalc>) {
  return [
    { label: "Biaya Administrasi", value: c.commission },
    { label: "Biaya Layanan (program)", value: c.service },
    { label: "Biaya Transaksi (pembayaran)", value: c.transaction },
    { label: "Ongkir ditanggung seller", value: c.shipping },
    { label: "Ongkir Retur", value: c.returnShipping },
    { label: "Komisi Affiliate", value: c.affiliate },
    { label: "Program Hemat Biaya Kirim", value: c.program },
    { label: "Proses Pesanan", value: c.processing },
    { label: "Pajak", value: c.tax },
    { label: "Voucher Toko", value: c.voucher },
    { label: c.other < 0 ? "Kompensasi & penyesuaian" : "Biaya Lainnya", value: c.other },
  ].filter((f) => Math.abs(f.value) >= 1);
}

/** The calculator's parameters from Finance rates. */
function modelFrom(rates: CalcRates, d: CalcDefaults): FinanceModel {
  return {
    commission: r2(rates.commission * 100),
    service: r2(rates.service * 100),
    transaction: r2(rates.transaction * 100),
    affiliate: r2(rates.affiliate * 100),
    program: r2(rates.program * 100),
    tax: r2((rates.tax ?? 0) * 100),
    voucher: r2((rates.voucher ?? 0) * 100),
    other: r2(rates.other * 100),
    processing: Math.round(rates.processing_per_order),
    shipping: Math.round(rates.shipping_per_order),
    returnShipping: Math.round(rates.return_shipping_per_order ?? 0),
    roas: r2(rates.roas),
    opsPerOrder: Math.round(d.costs.per_order),
    opsPct: r2(d.costs.percentage * 100),
    fixedPerMonth: Math.round(d.costs.fixed_per_month),
    unitsPerMonth: Math.round(d.costs.units_per_month),
  };
}

const fmtNum = (n: number) => Math.round(n || 0).toLocaleString("id-ID");
const fmtPct = (n: number) => (Number.isFinite(n) ? n : 0).toFixed(2);

function safeEvaluateMath(expr: string): number | "Error" | "" {
  const converted = expr.replace(/%/g, "/100").replace(/[^0-9+\-*/().\s]/g, "").trim();
  if (!converted) return "";
  try {
    const fn = new Function(`return (${converted})`);
    const res = fn();
    if (typeof res === "number" && Number.isFinite(res)) {
      return res;
    }
    return "Error";
  } catch {
    return "Error";
  }
}

function CalcField({
  label,
  value,
  onChange,
  prefix = "Rp",
  suffix = "",
  hint = "",
  min = 0,
}: {
  label: string;
  value: number;
  onChange: (next: number) => void;
  prefix?: string;
  suffix?: string;
  hint?: string;
  min?: number;
}) {
  const isCurrency = prefix === "Rp";

  return (
    <label className="block space-y-1">
      <span className="block text-[11.5px] font-semibold text-[#334155]">{label}</span>
      <div className="flex h-9.5 items-center overflow-hidden rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] transition focus-within:border-[#059669] focus-within:bg-white">
        {prefix && (
          <span className="flex h-full items-center border-r border-[#E2E8F0] bg-[#F1F5F9] px-2.5 text-[11.5px] font-bold text-[#64748B]">
            {prefix}
          </span>
        )}
        {isCurrency ? (
          <input
            type="text"
            inputMode="numeric"
            value={value ? Math.round(value).toLocaleString("id-ID") : "0"}
            onChange={(e) => {
              const raw = e.target.value.replace(/[^0-9]/g, "");
              const parsed = parseInt(raw, 10);
              onChange(Number.isNaN(parsed) ? 0 : parsed);
            }}
            className="h-full min-w-0 flex-1 bg-transparent px-3 text-right font-mono text-[13px] font-semibold text-[#0F172A] focus:outline-none"
          />
        ) : (
          <input
            type="number"
            min={min}
            step="any"
            value={value}
            onChange={(e) => onChange(parseFloat(e.target.value) || 0)}
            className="h-full min-w-0 flex-1 bg-transparent px-3 text-right font-mono text-[13px] font-semibold text-[#0F172A] focus:outline-none"
          />
        )}
        {suffix && (
          <span className="flex h-full items-center border-l border-[#E2E8F0] bg-[#F1F5F9] px-2.5 text-[11.5px] font-bold text-[#64748B]">
            {suffix}
          </span>
        )}
      </div>
      {hint && <p className="text-[11px] leading-snug text-[#64748B]">{hint}</p>}
    </label>
  );
}

export default function FinanceProfitCalculatorPage() {
  const { authFetch } = useAuth();
  const { activeStore, visibleStores, canViewAllStores, selectedStoreScope } = useSellerStores();

  const [activeTab, setActiveTab] = useState<"single" | "variasi">("single");

  // ---- Multi-Variation State ----
  const [variationsData, setVariationsData] = useState<ProductCostRow[]>([]);
  const [vLoading, setVLoading] = useState(true);
  const [vSearch, setVSearch] = useState("");
  const [vCurrentPage, setVCurrentPage] = useState(1);
  const [vTotalItems, setVTotalItems] = useState(0);
  const vItemsPerPage = 12;
  const [vInputs, setVInputs] = useState<Record<string, { hargaJual: number; iklan: number }>>({});

  const [bulkMarkup, setBulkMarkup] = useState(50);
  const [bulkQty, setBulkQty] = useState(100);
  const [bulkIklan, setBulkIklan] = useState(0);

  const fetchVariations = useCallback(() => {
    setVLoading(true);
    const query = `/api/v1/finance/product-cost?search=${encodeURIComponent(vSearch)}&page=${vCurrentPage}&limit=${vItemsPerPage}`;
    authFetch(query)
      .then((res) => res.json())
      .then((json) => {
        const list: ProductCostRow[] = Array.isArray(json.data) ? json.data : [];
        setVariationsData(list);
        setVTotalItems(json.total || 0);
        setVInputs((prev) => {
          const updated = { ...prev };
          for (const item of list) {
            const key = String(item.id);
            if (!updated[key]) {
              updated[key] = {
                hargaJual: Math.round((item.cogs || 0) * (1 + bulkMarkup / 100)) || 50000,
                iklan: bulkIklan,
              };
            }
          }
          return updated;
        });
        setVLoading(false);
      })
      .catch(() => {
        setVLoading(false);
      });
  }, [vSearch, vCurrentPage, authFetch, bulkMarkup, bulkIklan]);

  useEffect(() => {
    if (activeTab === "variasi") {
      fetchVariations();
    }
  }, [activeTab, fetchVariations]);

  function handleApplyBulk() {
    setVInputs((prev) => {
      const updated = { ...prev };
      for (const item of variationsData) {
        updated[String(item.id)] = {
          hargaJual: Math.round((item.cogs || 0) * (1 + bulkMarkup / 100)) || 50000,
          iklan: bulkIklan,
        };
      }
      return updated;
    });
  }

  function handleVInputChange(id: string | number, hargaJual: number) {
    const key = String(id);
    setVInputs((prev) => ({
      ...prev,
      [key]: {
        hargaJual,
        iklan: prev[key]?.iklan ?? bulkIklan,
      },
    }));
  }

  function calculateRowProfit(item: ProductCostRow) {
    const key = String(item.id);
    const itemInputs = vInputs[key] || {
      hargaJual: Math.round((item.cogs || 0) * (1 + bulkMarkup / 100)) || 50000,
      iklan: bulkIklan,
    };
    const hj = itemInputs.hargaJual;
    const ik = itemInputs.iklan ?? bulkIklan;
    // Same charges as the single SKU (Finance rates); ads as a share of sales instead of a ROAS.
    const c = financeCalc({ ...model, roas: ik > 0 ? 100 / ik : 0 }, hj, item.cogs || 0, bulkQty, unitsPerOrder);
    return { hargaJual: hj, iklan: ik, revenue: c.revenue, totalBiaya: c.total, profit: c.profit, margin: c.margin, roi: c.roi };
  }

  // ---- Single SKU Autocomplete & Simulation State ----
  const [searchQuery, setSearchQuery] = useState("");
  const [searchResults, setSearchResults] = useState<ProductCostRow[]>([]);
  const [isSearching, setIsSearching] = useState(false);
  const [showDropdown, setShowDropdown] = useState(false);
  const [selectedProduct, setSelectedProduct] = useState<ProductCostRow | null>(null);

  const [hargaJual, setHargaJual] = useState(0);
  const [hargaCogs, setHargaCogs] = useState(0);
  const [unitsPerOrder, setUnitsPerOrder] = useState(1);
  const [qty, setQty] = useState(100);
  const [model, setModel] = useState<FinanceModel>(EMPTY_MODEL);
  const setM = (k: keyof FinanceModel) => (v: number) => setModel((prev) => ({ ...prev, [k]: v }));
  const [defaults, setDefaults] = useState<CalcDefaults | null>(null);
  const [ratesSource, setRatesSource] = useState<"store" | "product" | "manual">("store");
  const [priceDialog, setPriceDialog] = useState(false);
  // Rates typed before the store's defaults arrived are kept.
  const editedRef = useRef(false);
  useEffect(() => {
    if (ratesSource === "manual") editedRef.current = true;
  }, [ratesSource]);
  const [targetMargin, setTargetMargin] = useState(20);
  const [scenario, setScenario] = useState<ScenarioKey>("base");

  // ---- Mini Quick Calculator ----
  const [showMiniCalc, setShowMiniCalc] = useState(false);
  const [calcExpr, setCalcExpr] = useState("");
  const calcResult = useMemo(() => safeEvaluateMath(calcExpr), [calcExpr]);

  useEffect(() => {
    if (!searchQuery.trim()) {
      setSearchResults([]);
      return;
    }
    const timer = setTimeout(async () => {
      setIsSearching(true);
      try {
        const res = await authFetch(`/api/v1/finance/product-cost?limit=15&search=${encodeURIComponent(searchQuery)}`);
        if (res.ok) {
          const json = await res.json();
          setSearchResults(Array.isArray(json.data) ? json.data : []);
        }
      } finally {
        setIsSearching(false);
      }
    }, 280);
    return () => clearTimeout(timer);
  }, [searchQuery, authFetch]);

  // Start from the store's own rates of the last 30 days.
  useEffect(() => {
    let alive = true;
    authFetch("/api/v1/finance/calculator-defaults")
      .then((res) => (res.ok ? res.json() : null))
      .then((d: CalcDefaults | null) => {
        if (!alive || !d) return;
        setDefaults(d);
        if (editedRef.current) return;
        setModel(modelFrom(d.store, d));
        if (d.store.units_per_order > 0) setUnitsPerOrder(r2(d.store.units_per_order));
        setRatesSource("store");
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [authFetch]);

  async function loadProductRates(sku: string) {
    try {
      const res = await authFetch(`/api/v1/finance/calculator-defaults?sku=${encodeURIComponent(sku)}`);
      if (!res.ok) return;
      const d: CalcDefaults = await res.json();
      setDefaults(d);
      const rates = d.product ?? d.store;
      setModel(modelFrom(rates, d));
      if (rates.units_per_order > 0) setUnitsPerOrder(r2(rates.units_per_order));
      if (d.product && d.product.price > 0) setHargaJual(d.product.price);
      setRatesSource(d.product ? "product" : "store");
    } catch {
      /* keep the current rates */
    }
  }

  function selectProduct(prod: ProductCostRow) {
    setSelectedProduct(prod);
    if (prod.variation_sku) void loadProductRates(prod.variation_sku);
    setSearchQuery(prod.name);
    setShowDropdown(false);
    if (prod.cogs !== undefined && prod.cogs !== null) {
      setHargaCogs(prod.cogs);
      if (hargaJual === 0 && prod.cogs > 0) {
        setHargaJual(Math.round(prod.cogs * 1.5));
      }
    }
  }

  function clearSelectedProduct() {
    setSelectedProduct(null);
    setSearchQuery("");
    setSearchResults([]);
  }

  const scenarioMultiplier: Record<ScenarioKey, number> = { base: 1, optimis: 1.2, pesimis: 0.8 };
  const scenarioQty = Math.max(1, Math.round(qty * scenarioMultiplier[scenario]));

  const calc = financeCalc(model, hargaJual, hargaCogs, scenarioQty, unitsPerOrder);
  const revenue = calc.revenue;
  const totalCogs = calc.cogs;
  const totalIklan = calc.ads;
  const totalBiaya = calc.total;
  const profit = calc.profit;
  const marginPct = calc.margin;
  const roi = calc.roi;
  const roas = model.roas;
  const returnOnCogs = totalCogs > 0 ? (profit / totalCogs) * 100 : 0;
  const totalPlatformPct = pct(model) * 100;
  const hargaTargetMargin = priceForMargin(model, hargaCogs, unitsPerOrder, targetMargin);
  const roasImpas = breakEvenROAS(model, hargaJual, hargaCogs, unitsPerOrder);

  const costBars = [
    { label: "HPP (Modal)", value: calc.cogs, barClass: "bg-[#0F172A]" },
    {
      label: "Biaya marketplace",
      value: calc.marketplace,
      barClass: "bg-[#0284C7]",
      subs: marketplaceLines(calc),
    },
    { label: `Iklan (termasuk PPN 11% ${formatIDR(calc.adsTax)})`, value: calc.ads, barClass: "bg-[#DC2626]" },
    { label: "Cost Management per pesanan", value: calc.opsOrder, barClass: "bg-[#DB2777]" },
    { label: "Cost Management % penjualan", value: calc.opsPct, barClass: "bg-[#D97706]" },
    { label: "Bagian biaya tetap & pengeluaran", value: calc.fixed, barClass: "bg-[#059669]" },
  ].map((c) => ({
    subs: [] as { label: string; value: number }[],
    ...c,
    pct: totalBiaya > 0 ? (c.value / totalBiaya) * 100 : 0,
  }));

  const isProfit = profit >= 0;
  const totalPages = Math.max(1, Math.ceil(vTotalItems / vItemsPerPage));

  const scopeBadgeLabel =
    selectedStoreScope === "NONE"
      ? "Belum Ada Akses Store"
      : activeStore
        ? `${activeStore.storeCode} · ${activeStore.storeName}`
        : !canViewAllStores
          ? `Semua Store Diizinkan (${visibleStores.length} Store)`
          : `Semua Store Seller (${visibleStores.length} Store)`;

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="PROVIO FINANCE · UNIT ECONOMICS & PRICING SIMULATOR"
        title="Profit & Margin Calculator"
        description="Simulasi struktur harga jual, HPP, potongan biaya marketplace, alokasi iklan, sensitivitas margin, dan titik harga ideal untuk Single SKU maupun Multi-Variasi."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <span className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#A7F3D0] bg-[#ECFDF5] px-3 text-[12px] font-semibold text-[#065F46]">
              <Store className="h-3.5 w-3.5" />
              <span>{scopeBadgeLabel}</span>
            </span>

            {/* Mode Segmented Control */}
            <div className="inline-flex rounded-xl border border-[#DCE3EE] bg-white p-1">
              <button
                type="button"
                onClick={() => setActiveTab("single")}
                className={cn(
                  "inline-flex items-center gap-1.5 rounded-lg px-3 py-1 text-[12px] font-semibold transition",
                  activeTab === "single"
                    ? "bg-[#059669] text-white shadow-2xs"
                    : "text-[#475569] hover:text-[#0F172A]",
                )}
              >
                <Package className="h-3.5 w-3.5" />
                <span>Single SKU</span>
              </button>
              <button
                type="button"
                onClick={() => setActiveTab("variasi")}
                className={cn(
                  "inline-flex items-center gap-1.5 rounded-lg px-3 py-1 text-[12px] font-semibold transition",
                  activeTab === "variasi"
                    ? "bg-[#059669] text-white shadow-2xs"
                    : "text-[#475569] hover:text-[#0F172A]",
                )}
              >
                <Layers className="h-3.5 w-3.5" />
                <span>Multi-Variasi</span>
              </button>
            </div>
          </div>
        }
      />

      {priceDialog && selectedProduct?.variation_sku && (
        <PriceUpdateDialog
          sku={selectedProduct.variation_sku}
          productName={selectedProduct.name}
          initialPrice={hargaJual}
          evaluate={(price) => financeCalc(model, price, hargaCogs, Math.max(1, unitsPerOrder), Math.max(1, unitsPerOrder))}
          onClose={() => setPriceDialog(false)}
        />
      )}

      {activeTab === "single" ? (
        <div className="space-y-4">
          {/* Scenario Selector Strip */}
          <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-3">
            {(
              [
                {
                  key: "base",
                  title: "Skenario Base Case",
                  sub: `${formatNumber(qty)} unit terjual (100%)`,
                  icon: Target,
                  activeClass: "border-[#059669] bg-[#ECFDF5]/65 text-[#065F46]",
                },
                {
                  key: "optimis",
                  title: "Skenario Optimis (+20%)",
                  sub: `${formatNumber(Math.round(qty * 1.2))} unit terjual`,
                  icon: TrendingUp,
                  activeClass: "border-[#0284C7] bg-[#F0F9FF] text-[#075985]",
                },
                {
                  key: "pesimis",
                  title: "Skenario Pesimis (-20%)",
                  sub: `${formatNumber(Math.round(qty * 0.8))} unit terjual`,
                  icon: AlertTriangle,
                  activeClass: "border-[#D97706] bg-[#FFFBEB] text-[#92400E]",
                },
              ] as const
            ).map((s) => {
              const Icon = s.icon;
              const active = scenario === s.key;
              return (
                <button
                  key={s.key}
                  type="button"
                  onClick={() => setScenario(s.key)}
                  className={cn(
                    "flex items-center justify-between rounded-2xl border px-4 py-3 text-left transition",
                    active
                      ? `${s.activeClass} shadow-2xs`
                      : "border-[#E6ECF5] bg-white text-[#475569] hover:border-[#CBD5E1] hover:bg-[#FAFBFD]",
                  )}
                >
                  <div>
                    <p className="text-[12.5px] font-bold">{s.title}</p>
                    <p className="text-[11px] opacity-80">{s.sub}</p>
                  </div>
                  <Icon className="h-4 w-4 shrink-0" />
                </button>
              );
            })}
          </div>

          <div className="grid grid-cols-1 gap-4 xl:grid-cols-12">
            {/* LEFT COLUMN: INPUT PARAMETERS */}
            <div className="space-y-4 xl:col-span-5">
              {/* 1. Product & Volume Card */}
              <div className="relative rounded-2xl border border-[#E6ECF5] bg-white p-5">
                <div className="mb-4 flex items-center justify-between">
                  <div>
                    <h2 className="text-[14px] font-bold text-[#0F172A]">1. Data Produk &amp; Volume</h2>
                    <p className="text-[11.5px] text-[#64748B]">Cari SKU untuk mengisi HPP &amp; tarif otomatis</p>
                  </div>
                  <button
                    type="button"
                    onClick={() => setShowMiniCalc((v) => !v)}
                    className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-[#DCE3EE] bg-[#F8FAFC] px-2.5 text-[11.5px] font-semibold text-[#334155] hover:bg-[#F1F5F9]"
                  >
                    <Calculator className="h-3.5 w-3.5 text-[#059669]" />
                    <span>{showMiniCalc ? "Tutup" : "Hitung Cepat"}</span>
                  </button>
                </div>

                {/* Quick Mini Calculator Popover */}
                {showMiniCalc && (
                  <div className="absolute top-14 right-5 z-30 w-60 rounded-2xl border border-[#DCE3EE] bg-white p-3.5 shadow-xl">
                    <div className="mb-2 flex items-center justify-between">
                      <span className="text-[11px] font-bold tracking-wider text-[#64748B] uppercase">
                        Kalkulator Cepat
                      </span>
                      <button type="button" onClick={() => setShowMiniCalc(false)} className="text-[#94A3B8] hover:text-[#334155]">
                        <X className="h-3.5 w-3.5" />
                      </button>
                    </div>
                    <input
                      type="text"
                      placeholder="mis. 45000 + 2500"
                      value={calcExpr}
                      onChange={(e) => setCalcExpr(e.target.value)}
                      className="h-9 w-full rounded-lg border border-[#CBD5E1] bg-[#F8FAFC] px-2.5 font-mono text-[12.5px] font-semibold text-[#0F172A] focus:border-[#059669] focus:outline-none"
                    />
                    <div className="mt-2 flex items-center justify-between rounded-lg bg-[#F1F5F9] px-2.5 py-1.5 text-[11.5px]">
                      <span className="font-medium text-[#64748B]">Hasil:</span>
                      <strong className="font-mono text-[#059669]">
                        {typeof calcResult === "number" ? formatIDR(Math.round(calcResult)) : calcResult || "0"}
                      </strong>
                    </div>
                    <div className="mt-2 grid grid-cols-4 gap-1">
                      {["(", ")", "%", "/", "7", "8", "9", "*", "4", "5", "6", "-", "1", "2", "3", "+", "0", ".", "⌫", "C"].map(
                        (ch) => (
                          <button
                            key={ch}
                            type="button"
                            onClick={() => {
                              if (ch === "C") setCalcExpr("");
                              else if (ch === "⌫") setCalcExpr((p) => p.slice(0, -1));
                              else setCalcExpr((p) => p + ch);
                            }}
                            className={cn(
                              "h-7 rounded-md border text-[11.5px] font-bold transition",
                              ch === "C"
                                ? "border-[#FECACA] bg-[#FEF2F2] text-[#B91C1C]"
                                : "border-[#E2E8F0] bg-[#F8FAFC] text-[#334155] hover:bg-[#E2E8F0]",
                            )}
                          >
                            {ch}
                          </button>
                        ),
                      )}
                    </div>
                    {typeof calcResult === "number" && (
                      <div className="mt-2.5 grid grid-cols-1 gap-1 border-t border-[#F1F5F9] pt-2">
                        <button
                          type="button"
                          onClick={() => {
                            setHargaJual(Math.round(calcResult));
                            setShowMiniCalc(false);
                          }}
                          className="rounded-lg bg-[#ECFDF5] py-1 text-[11px] font-semibold text-[#065F46] hover:bg-[#D1FAE5]"
                        >
                          Salin ke Harga Jual
                        </button>
                        <button
                          type="button"
                          onClick={() => {
                            setHargaCogs(Math.round(calcResult));
                            setShowMiniCalc(false);
                          }}
                          className="rounded-lg bg-[#F0F9FF] py-1 text-[11px] font-semibold text-[#0369A1] hover:bg-[#E0F2FE]"
                        >
                          Salin ke HPP / COGS
                        </button>
                        <button
                          type="button"
                          onClick={() => {
                            setModel((prev) => ({ ...prev, roas: Math.round(calcResult * 100) / 100 }));
                            setRatesSource("manual");
                            setShowMiniCalc(false);
                          }}
                          className="rounded-lg bg-[#FFFBEB] py-1 text-[11px] font-semibold text-[#B45309] hover:bg-[#FEF3C7]"
                        >
                          Salin ke ROAS Iklan
                        </button>
                      </div>
                    )}
                  </div>
                )}

                {/* Product Autocomplete */}
                <div className="relative mb-3.5">
                  <span className="mb-1 block text-[11.5px] font-semibold text-[#334155]">
                    Cari Produk / SKU Master
                  </span>
                  <div className="flex h-9.5 items-center rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] px-3 focus-within:border-[#059669] focus-within:bg-white">
                    <Search className="mr-2 h-3.5 w-3.5 shrink-0 text-[#94A3B8]" />
                    <input
                      type="text"
                      placeholder="Ketik nama produk atau kode SKU…"
                      value={searchQuery}
                      onChange={(e) => {
                        setSearchQuery(e.target.value);
                        setShowDropdown(true);
                      }}
                      onFocus={() => setShowDropdown(true)}
                      onBlur={() => setTimeout(() => setShowDropdown(false), 180)}
                      className="h-full min-w-0 flex-1 bg-transparent text-[12.5px] font-medium text-[#0F172A] focus:outline-none"
                    />
                    {searchQuery && (
                      <button
                        type="button"
                        onClick={clearSelectedProduct}
                        className="ml-1 rounded p-0.5 text-[#94A3B8] hover:text-[#334155]"
                      >
                        <X className="h-3.5 w-3.5" />
                      </button>
                    )}
                  </div>

                  {selectedProduct && (
                    <div className="mt-2 flex items-center justify-between rounded-xl border border-[#A7F3D0] bg-[#ECFDF5]/60 px-3 py-1.5 text-[11.5px] text-[#065F46]">
                      <span className="truncate font-semibold">
                        SKU: <strong className="font-mono">{selectedProduct.variation_sku || "DEFAULT"}</strong> · HPP{" "}
                        {formatIDR(selectedProduct.cogs || 0)}
                      </span>
                      <button type="button" onClick={clearSelectedProduct} className="ml-2 shrink-0 underline">
                        Reset
                      </button>
                    </div>
                  )}
                  {selectedProduct?.variation_sku && (
                    <button
                      type="button"
                      disabled={hargaJual < 100}
                      onClick={() => setPriceDialog(true)}
                      className="mt-2 inline-flex h-9 w-full items-center justify-center gap-1.5 rounded-xl bg-[#EE4D2D] px-3 text-[12.5px] font-semibold text-white shadow-2xs transition hover:bg-[#D73211] disabled:opacity-50"
                    >
                      <Upload className="h-3.5 w-3.5" />
                      Update harga {hargaJual >= 100 ? formatIDR(hargaJual) : ""} ke marketplace
                    </button>
                  )}

                  {showDropdown && (searchQuery.trim() !== "" || searchResults.length > 0) && (
                    <div className="absolute top-full right-0 left-0 z-20 mt-1.5 max-h-56 overflow-y-auto rounded-xl border border-[#DCE3EE] bg-white shadow-lg">
                      {isSearching ? (
                        <div className="px-3 py-3 text-center text-[12px] text-[#64748B]">Mencari SKU…</div>
                      ) : searchResults.length === 0 ? (
                        <div className="px-3 py-3 text-center text-[12px] text-[#64748B]">Produk tidak ditemukan</div>
                      ) : (
                        searchResults.map((prod) => (
                          <button
                            key={String(prod.id)}
                            type="button"
                            onClick={() => selectProduct(prod)}
                            className="flex w-full flex-col border-b border-[#F1F5F9] px-3.5 py-2.5 text-left transition last:border-none hover:bg-[#F8FAFC]"
                          >
                            <span className="truncate text-[12.5px] font-bold text-[#0F172A]">{prod.name}</span>
                            <span className="mt-0.5 flex items-center gap-2 text-[11px] text-[#64748B]">
                              <span className="font-mono font-semibold text-[#059669]">
                                {prod.variation_sku || "DEFAULT"}
                              </span>
                              <span>·</span>
                              <span>HPP {formatIDR(prod.cogs || 0)}</span>
                            </span>
                          </button>
                        ))
                      )}
                    </div>
                  )}
                </div>

                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <CalcField
                    label="Harga Jual Bersih / Unit"
                    value={hargaJual}
                    onChange={setHargaJual}
                    hint="Setelah diskon penjual, seperti Penjualan Bersih di Finance"
                  />
                  <CalcField
                    label="HPP (COGS) / Unit"
                    value={hargaCogs}
                    onChange={setHargaCogs}
                    hint="Modal pokok produk per unit"
                  />
                  <CalcField
                    label="Unit / Pesanan"
                    value={unitsPerOrder}
                    onChange={(v) => setUnitsPerOrder(Math.max(1, v))}
                    prefix=""
                    suffix="unit"
                    min={1}
                    hint="Rata-rata unit dalam satu pesanan; biaya per pesanan dibagi ke unitnya"
                  />
                  <CalcField
                    label="Estimasi Volume"
                    value={qty}
                    onChange={(v) => setQty(Math.max(1, Math.round(v)))}
                    prefix=""
                    suffix="unit"
                    min={1}
                  />
                </div>
              </div>

              {/* 2. Charges as PROViO Finance applies them */}
              <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
                <div className="mb-3 flex flex-wrap items-start justify-between gap-2">
                  <div className="min-w-0">
                    <h2 className="text-[14px] font-bold text-[#0F172A]">2. Potongan &amp; Biaya (seperti Finance)</h2>
                    <p className="text-[11.5px] text-[#64748B]">
                      {ratesSource === "product"
                        ? "Dari potongan nyata produk ini"
                        : ratesSource === "store"
                          ? "Dari rata-rata toko"
                          : "Diubah manual"}
                      {defaults ? ` · ${defaults.from} – ${defaults.to}` : ""}
                    </p>
                  </div>
                  {defaults && ratesSource === "manual" && (
                    <button
                      type="button"
                      onClick={() => {
                        const product = defaults.product;
                        const rates = product ?? defaults.store;
                        setModel(modelFrom(rates, defaults));
                        if (rates.units_per_order > 0) setUnitsPerOrder(r2(rates.units_per_order));
                        setRatesSource(product ? "product" : "store");
                      }}
                      className="rounded-lg border border-[#DCE3EE] px-2.5 py-1 text-[11px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
                    >
                      Kembalikan ke data Finance
                    </button>
                  )}
                </div>

                <RateGroup
                  title="Biaya marketplace · % penjualan"
                  total={`${fmtPct(totalPlatformPct)}%`}
                  onEdit={() => setRatesSource("manual")}
                  rows={[
                    { label: "Biaya Administrasi", value: model.commission, set: setM("commission"), suffix: "%" },
                    { label: "Biaya Layanan (program)", value: model.service, set: setM("service"), suffix: "%" },
                    { label: "Biaya Transaksi (pembayaran)", value: model.transaction, set: setM("transaction"), suffix: "%", optional: true },
                    { label: "Komisi Affiliate", value: model.affiliate, set: setM("affiliate"), suffix: "%", optional: true },
                    { label: "Program Hemat Biaya Kirim", value: model.program, set: setM("program"), suffix: "%", optional: true },
                    { label: "Pajak", value: model.tax, set: setM("tax"), suffix: "%", optional: true },
                    { label: "Voucher Toko", value: model.voucher, set: setM("voucher"), suffix: "%", optional: true },
                    {
                      label: model.other < 0 ? "Kompensasi & penyesuaian" : "Biaya Lainnya",
                      hint: model.other < 0 ? "Negatif: Shopee mengembalikan" : undefined,
                      value: model.other,
                      set: setM("other"),
                      suffix: "%",
                      optional: true,
                      min: -100,
                    },
                  ]}
                />
                <RateGroup
                  title="Biaya marketplace · per pesanan"
                  total={formatIDR(perOrderFees(model))}
                  onEdit={() => setRatesSource("manual")}
                  rows={[
                    { label: "Proses Pesanan", value: model.processing, set: setM("processing"), money: true },
                    { label: "Ongkir ditanggung seller", value: model.shipping, set: setM("shipping"), money: true, optional: true },
                    { label: "Ongkir Retur", value: model.returnShipping, set: setM("returnShipping"), money: true, optional: true },
                  ]}
                />
                <RateGroup
                  title="Iklan"
                  total={model.roas > 0 ? `${formatIDR((hargaJual / model.roas) * (1 + PPN))}/unit` : "tanpa iklan"}
                  onEdit={() => setRatesSource("manual")}
                  rows={[
                    {
                      label: "ROAS (seperti di Shopee)",
                      hint: `0 = tanpa iklan · + PPN 11% · impas ${roasImpas > 0 ? `${roasImpas.toFixed(2)}x` : "—"}`,
                      value: model.roas,
                      set: setM("roas"),
                      suffix: "x",
                      tone: model.roas > 0 && roasImpas > 0 && model.roas < roasImpas ? "bad" : undefined,
                    },
                  ]}
                />
                <RateGroup
                  title="Cost Management"
                  total={`${formatIDR(model.opsPerOrder)}/pesanan`}
                  onEdit={() => setRatesSource("manual")}
                  rows={[
                    { label: "Biaya per pesanan", hint: "Packing dll.", value: model.opsPerOrder, set: setM("opsPerOrder"), money: true },
                    { label: "Biaya % penjualan", value: model.opsPct, set: setM("opsPct"), suffix: "%", optional: true },
                    { label: "Biaya tetap / bulan", hint: "Gaji, sewa, pengeluaran", value: model.fixedPerMonth, set: setM("fixedPerMonth"), money: true },
                    {
                      label: "Unit terjual / bulan",
                      hint: `Biaya tetap ${formatIDR(model.unitsPerMonth > 0 ? model.fixedPerMonth / model.unitsPerMonth : 0)}/unit`,
                      value: model.unitsPerMonth,
                      set: setM("unitsPerMonth"),
                      suffix: "unit",
                    },
                  ]}
                />
              </div>

              {/* 3. Target Margin & Recommended Price Card */}
              <div className="rounded-2xl border border-[#A7F3D0] bg-[#ECFDF5]/45 p-5">
                <div className="mb-3 flex items-center justify-between">
                  <div className="inline-flex items-center gap-1.5 text-[14px] font-bold text-[#065F46]">
                    <Target className="h-4 w-4 text-[#059669]" />
                    <span>3. Target Margin &amp; Harga Ideal</span>
                  </div>
                </div>

                <CalcField
                  label="Target Net Margin yang Diinginkan"
                  value={targetMargin}
                  onChange={setTargetMargin}
                  prefix=""
                  suffix="%"
                  hint="Memperhitungkan potongan Shopee, iklan (dengan ROAS yang sama), dan Cost Management yang ikut naik seiring harga"
                />

                <div className="mt-3.5 flex items-center justify-between gap-3 rounded-xl border border-[#A7F3D0] bg-white p-3.5">
                  <div>
                    <p className="text-[11px] font-semibold text-[#64748B]">
                      Harga Jual Minimum (Margin {targetMargin}%):
                    </p>
                    <p className="mt-0.5 font-mono text-[19px] font-extrabold text-[#059669]">
                      {hargaTargetMargin > 0 ? formatIDR(hargaTargetMargin) : "—"}
                    </p>
                  </div>
                  {hargaTargetMargin > 0 && (
                    <button
                      type="button"
                      onClick={() => setHargaJual(hargaTargetMargin)}
                      className="inline-flex h-8.5 shrink-0 items-center gap-1 rounded-lg bg-[#059669] px-3 text-[11.5px] font-semibold text-white transition hover:bg-[#047857]"
                    >
                      <Wand2 className="h-3.5 w-3.5" />
                      <span>Pakai Harga</span>
                    </button>
                  )}
                </div>
              </div>
            </div>

            {/* RIGHT COLUMN: SIMULATION RESULTS */}
            <div className="space-y-4 xl:col-span-7">
              {/* Hero Net Profit Card */}
              <div
                className={cn(
                  "rounded-2xl border p-5",
                  isProfit ? "border-[#A7F3D0] bg-[#ECFDF5]/55" : "border-[#FECACA] bg-[#FEF2F2]/75",
                )}
              >
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div>
                    <p className="text-[11.5px] font-bold tracking-wider text-[#475569] uppercase">
                      Estimasi Laba Bersih ({scenario.toUpperCase()} · {formatNumber(scenarioQty)} Unit)
                    </p>
                    <p
                      className={cn(
                        "mt-1 font-mono text-[30px] leading-tight font-extrabold",
                        isProfit ? "text-[#059669]" : "text-[#DC2626]",
                      )}
                    >
                      {formatIDR(profit)}
                    </p>
                  </div>
                  <span
                    className={cn(
                      "rounded-xl px-3 py-1.5 font-mono text-[13px] font-extrabold",
                      isProfit ? "bg-[#059669] text-white" : "bg-[#DC2626] text-white",
                    )}
                  >
                    Net Margin {fmtPct(marginPct)}%
                  </span>
                </div>

                <div className="mt-4 grid grid-cols-2 gap-2.5 border-t border-black/[0.06] pt-3.5 sm:grid-cols-4">
                  <div>
                    <span className="block text-[11px] text-[#64748B]">Total Revenue</span>
                    <strong className="font-mono text-[13px] text-[#0F172A]">{formatIDR(revenue)}</strong>
                  </div>
                  <div>
                    <span className="block text-[11px] text-[#64748B]">Total Biaya</span>
                    <strong className="font-mono text-[13px] text-[#0F172A]">{formatIDR(totalBiaya)}</strong>
                  </div>
                  <div>
                    <span className="block text-[11px] text-[#64748B]">Total HPP (COGS)</span>
                    <strong className="font-mono text-[13px] text-[#0F172A]">{formatIDR(totalCogs)}</strong>
                  </div>
                  <div>
                    <span className="block text-[11px] text-[#64748B]">Return on COGS</span>
                    <strong className="font-mono text-[13px] text-[#0F172A]">{fmtPct(returnOnCogs)}%</strong>
                  </div>
                </div>
              </div>

              {/* Secondary Unit-Economics Metrics */}
              <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                <div className="rounded-2xl border border-[#E6ECF5] bg-white p-3.5">
                  <span className="text-[11px] font-semibold text-[#64748B]">ROI Total Biaya</span>
                  <p
                    className={cn(
                      "mt-1 font-mono text-[17px] font-extrabold",
                      roi >= 25 ? "text-[#059669]" : roi >= 10 ? "text-[#D97706]" : "text-[#DC2626]",
                    )}
                  >
                    {fmtPct(roi)}%
                  </p>
                  <span className="text-[10.5px] text-[#94A3B8]">Profit ÷ Total Biaya</span>
                </div>

                <div className="rounded-2xl border border-[#E6ECF5] bg-white p-3.5">
                  <span className="text-[11px] font-semibold text-[#64748B]">Efisiensi ROAS</span>
                  <p className="mt-1 font-mono text-[17px] font-extrabold text-[#0284C7]">
                    {roas > 0 ? `${roas.toFixed(2)}x` : "—"}
                  </p>
                  <span className="text-[10.5px] text-[#94A3B8]">Penjualan ÷ iklan sebelum PPN · impas {roasImpas > 0 ? `${roasImpas.toFixed(2)}x` : "—"}</span>
                </div>

                <div className="rounded-2xl border border-[#E6ECF5] bg-white p-3.5">
                  <span className="text-[11px] font-semibold text-[#64748B]">Profit / Unit</span>
                  <p
                    className={cn(
                      "mt-1 font-mono text-[17px] font-extrabold",
                      isProfit ? "text-[#059669]" : "text-[#DC2626]",
                    )}
                  >
                    {formatIDR(profit / scenarioQty)}
                  </p>
                  <span className="text-[10.5px] text-[#94A3B8]">Laba bersih per PCS</span>
                </div>

                <div className="rounded-2xl border border-[#E6ECF5] bg-white p-3.5">
                  <span className="text-[11px] font-semibold text-[#64748B]">Profit / Pesanan</span>
                  <p
                    className={cn(
                      "mt-1 font-mono text-[17px] font-extrabold",
                      isProfit ? "text-[#059669]" : "text-[#DC2626]",
                    )}
                  >
                    {formatIDR((profit / scenarioQty) * unitsPerOrder)}
                  </p>
                  <span className="text-[10.5px] text-[#94A3B8]">{unitsPerOrder} unit/pesanan</span>
                </div>
              </div>

              {/* One order, laid out like Finance's "Rincian Profit Bersih" */}
              <OrderBreakdown model={model} price={hargaJual} hpp={hargaCogs} unitsPerOrder={unitsPerOrder} />

              {/* Cost Breakdown Bars + Cashflow Equation */}
              <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
                <div className="mb-3.5 flex items-center justify-between">
                  <h3 className="text-[14px] font-bold text-[#0F172A]">Struktur &amp; Proporsi Komponen Biaya</h3>
                  <span className="text-[11.5px] font-medium text-[#64748B]">
                    Total Biaya: <strong className="font-mono text-[#0F172A]">{formatIDR(totalBiaya)}</strong>
                  </span>
                </div>

                <div className="space-y-2.5">
                  {costBars.map((c) => (
                    <div key={c.label} className="space-y-1">
                      <div className="flex items-center justify-between text-[12px]">
                        <span className="font-medium text-[#334155]">{c.label}</span>
                        <div className="font-mono">
                          <span className="font-bold text-[#0F172A]">{formatIDR(c.value)}</span>
                          <span className="ml-2 inline-block w-12 text-right text-[11px] text-[#64748B]">
                            {fmtPct(c.pct)}%
                          </span>
                        </div>
                      </div>
                      <div className="h-1.5 w-full overflow-hidden rounded-full bg-[#F1F5F9]">
                        <div
                          className={cn("h-full rounded-full transition-all duration-300", c.barClass)}
                          style={{ width: `${Math.min(100, Math.max(0, c.pct))}%` }}
                        />
                      </div>
                      {c.subs.length > 0 && (
                        <div className="mt-1.5 ml-1 space-y-1 border-l-2 border-[#E2E8F0] pl-3">
                          {c.subs.map((x) => (
                            <div key={x.label} className="flex items-center justify-between gap-3 text-[11.5px] text-[#64748B]">
                              <span>{x.label}</span>
                              <span className="font-mono">
                                <span className={cn(x.value < 0 && "text-[#059669]")}>{formatIDR(x.value)}</span>
                                <span className="ml-2 inline-block w-12 text-right text-[10.5px]">
                                  {fmtPct(revenue > 0 ? (x.value / revenue) * 100 : 0)}%
                                </span>
                              </span>
                            </div>
                          ))}
                          <p className="text-[10.5px] text-[#94A3B8]">Persentase rincian terhadap penjualan bersih.</p>
                        </div>
                      )}
                    </div>
                  ))}
                </div>
              </div>

              {/* Price Sensitivity Matrix */}
              <div className="overflow-hidden rounded-2xl border border-[#E6ECF5] bg-white">
                <div className="border-b border-[#EEF2F6] px-5 py-3.5">
                  <h3 className="text-[14px] font-bold text-[#0F172A]">Analisis Sensitivitas Harga Jual</h3>
                  <p className="text-[11.5px] text-[#64748B]">
                    Simulasi dampak perubahan harga jual (-20% s/d +30%) terhadap margin &amp; ROI. Klik baris untuk menerapkan harga.
                  </p>
                </div>
                <div className="overflow-x-auto">
                  <table className="w-full border-collapse text-left text-[12px]">
                    <thead>
                      <tr className="border-b border-[#EEF2F6] bg-[#F8FAFC] text-[10.5px] font-bold tracking-wider text-[#64748B] uppercase">
                        <th className="px-4 py-2.5">Skenario Harga</th>
                        <th className="px-4 py-2.5 text-right">Revenue</th>
                        <th className="px-4 py-2.5 text-right">Laba Bersih</th>
                        <th className="px-4 py-2.5 text-right">Margin</th>
                        <th className="px-4 py-2.5 text-right">ROI</th>
                        <th className="px-4 py-2.5 text-center">Status</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-[#F1F5F9]">
                      {[-20, -10, 0, 10, 20, 30].map((pctChange) => {
                        const hj = Math.round(hargaJual * (1 + pctChange / 100));
                        const sim = financeCalc(model, hj, hargaCogs, scenarioQty, unitsPerOrder);
                        const rev = sim.revenue;
                        const pft = sim.profit;
                        const mgn = sim.margin;
                        const r = sim.roi;
                        const isCurrent = pctChange === 0;
                        const profitable = pft >= 0;

                        return (
                          <tr
                            key={pctChange}
                            onClick={() => hj > 0 && setHargaJual(hj)}
                            className={cn(
                              "cursor-pointer transition hover:bg-[#F8FAFC]",
                              isCurrent && "bg-[#ECFDF5]/55 font-semibold",
                            )}
                          >
                            <td className="px-4 py-2.5 font-mono text-[#0F172A]">
                              <span className="font-bold">{formatIDR(hj)}</span>
                              {pctChange !== 0 ? (
                                <span
                                  className={cn(
                                    "ml-1.5 text-[10.5px] font-bold",
                                    pctChange > 0 ? "text-[#059669]" : "text-[#DC2626]",
                                  )}
                                >
                                  ({pctChange > 0 ? `+${pctChange}%` : `${pctChange}%`})
                                </span>
                              ) : (
                                <span className="ml-1.5 rounded bg-[#059669]/15 px-1.5 py-0.5 font-sans text-[10px] font-bold text-[#065F46]">
                                  Saat Ini
                                </span>
                              )}
                            </td>
                            <td className="px-4 py-2.5 text-right font-mono text-[#475569]">{formatIDR(rev)}</td>
                            <td
                              className={cn(
                                "px-4 py-2.5 text-right font-mono font-bold",
                                profitable ? "text-[#059669]" : "text-[#DC2626]",
                              )}
                            >
                              {formatIDR(pft)}
                            </td>
                            <td className="px-4 py-2.5 text-right font-mono font-semibold text-[#0F172A]">
                              {fmtPct(mgn)}%
                            </td>
                            <td className="px-4 py-2.5 text-right font-mono text-[#475569]">{fmtPct(r)}%</td>
                            <td className="px-4 py-2.5 text-center">
                              <span
                                className={cn(
                                  "inline-flex rounded-md px-2 py-0.5 text-[10.5px] font-bold",
                                  profitable
                                    ? "bg-[#ECFDF5] text-[#065F46] ring-1 ring-[#A7F3D0]"
                                    : "bg-[#FEF2F2] text-[#B91C1C] ring-1 ring-[#FECACA]",
                                )}
                              >
                                {profitable ? "Profit" : "Rugi"}
                              </span>
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
              </div>

              {/* Financial Diagnostic Recommendations */}
              <div className="rounded-2xl border border-[#1E293B] bg-[#0F172A] p-5 text-white">
                <div className="mb-3 flex items-center gap-2 text-[12px] font-bold tracking-wider text-[#94A3B8] uppercase">
                  <Sparkles className="h-4 w-4 text-[#34D399]" />
                  <span>Diagnosis Unit Economics PROViO Finance</span>
                </div>

                {!hargaJual || hargaJual <= 0 ? (
                  <p className="rounded-xl border border-white/10 bg-white/5 px-4 py-3 text-[12.5px] text-[#94A3B8]">
                    Pilih SKU dari pencarian master produk atau masukkan <strong>Harga Jual</strong> dan{" "}
                    <strong>HPP</strong> untuk menampilkan rekomendasi kelayakan margin.
                  </p>
                ) : (
                  <div className="space-y-2 text-[12.5px]">
                    {Number(marginPct.toFixed(2)) < targetMargin ? (
                      <div className="flex items-start justify-between gap-3 rounded-xl border border-[#F87171]/30 bg-[#EF4444]/10 px-3.5 py-2.5 text-[#FECACA]">
                        <span>
                          Net margin saat ini (<strong>{fmtPct(marginPct)}%</strong>) masih di bawah target{" "}
                          <strong>{targetMargin}%</strong>. Sesuaikan harga jual ke{" "}
                          <strong className="font-mono text-white">{formatIDR(hargaTargetMargin)}</strong> atau evaluasi efisiensi HPP &amp; iklan.
                        </span>
                        {hargaTargetMargin > 0 && (
                          <button
                            type="button"
                            onClick={() => setHargaJual(hargaTargetMargin)}
                            className="shrink-0 rounded-lg bg-white/15 px-2.5 py-1 text-[11px] font-bold text-white hover:bg-white/25"
                          >
                            Terapkan
                          </button>
                        )}
                      </div>
                    ) : (
                      <div className="flex items-center gap-2 rounded-xl border border-[#34D399]/30 bg-[#10B981]/10 px-3.5 py-2.5 text-[#A7F3D0]">
                        <CheckCircle2 className="h-4 w-4 shrink-0 text-[#34D399]" />
                        <span>
                          Net margin <strong>{fmtPct(marginPct)}%</strong> telah melampaui target{" "}
                          <strong>{targetMargin}%</strong> dengan laba bersih{" "}
                          <strong className="font-mono text-white">{formatIDR(profit / scenarioQty)}</strong>/unit.
                        </span>
                      </div>
                    )}

                    {roi < 15 && (
                      <div className="rounded-xl border border-[#FBBF24]/30 bg-[#F59E0B]/10 px-3.5 py-2.5 text-[#FDE68A]">
                        ROI total biaya ({fmtPct(roi)}%) berada di bawah ambang sehat (15%). Tinjau rasio komisi promo &amp; biaya variabel per pesanan.
                      </div>
                    )}

                    {totalIklan > 0 && roas < 3 && (
                      <div className="rounded-xl border border-[#F87171]/30 bg-[#EF4444]/10 px-3.5 py-2.5 text-[#FECACA]">
                        ROAS efektif ({roas.toFixed(2)}x) relatif ketat terhadap struktur HPP. Optimalkan bid iklan di PROViO Growth agar ACOS turun.
                      </div>
                    )}
                  </div>
                )}
              </div>
            </div>
          </div>
        </div>
      ) : (
        /* ==================== MULTI-VARIATION BULK MATRIX ==================== */
        <div className="space-y-4">
          {/* Top Unified Bulk Parameters Card */}
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
            <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
              <div>
                <h2 className="text-[14.5px] font-bold text-[#0F172A]">Parameter Simulasi Massal Multi-Variasi</h2>
                <p className="text-[12px] text-[#64748B]">
                  Uji markup harga terhadap HPP lintas seluruh variasi SKU. Potongan Shopee dan Cost Management mengikuti parameter Finance di tab Single SKU; iklan ditambah PPN 11%.
                </p>
              </div>
              <button
                type="button"
                onClick={handleApplyBulk}
                className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#059669] px-4 text-[12.5px] font-semibold text-white shadow-2xs transition hover:bg-[#047857]"
              >
                <Wand2 className="h-3.5 w-3.5" />
                <span>Terapkan Markup ke Semua Baris</span>
              </button>
            </div>

            <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
              <CalcField
                label="Markup di Atas HPP"
                value={bulkMarkup}
                onChange={setBulkMarkup}
                prefix=""
                suffix="%"
              />
              <CalcField
                label="Iklan % Penjualan"
                value={bulkIklan}
                onChange={setBulkIklan}
                prefix=""
                suffix="%"
              />

              <CalcField
                label="Volume Simulasi"
                value={bulkQty}
                onChange={(v) => setBulkQty(Math.max(1, Math.round(v)))}
                prefix=""
                suffix="unit"
                min={1}
              />
              <CalcField
                label="Acuan Margin Sehat"
                value={targetMargin}
                onChange={setTargetMargin}
                prefix=""
                suffix="%"
              />
            </div>
          </div>

          {/* Multi-Variation Table Card */}
          <div className="overflow-hidden rounded-2xl border border-[#E6ECF5] bg-white">
            <div className="flex flex-col gap-3 border-b border-[#EEF2F6] p-4 sm:flex-row sm:items-center sm:justify-between">
              <div className="flex items-center gap-2">
                <Coins className="h-4 w-4 text-[#059669]" />
                <h3 className="text-[14px] font-bold text-[#0F172A]">Matriks Profitabilitas Variasi SKU</h3>
                <span className="rounded-lg bg-[#F1F5F9] px-2 py-0.5 text-[11px] font-semibold text-[#475569]">
                  {formatNumber(vTotalItems)} SKU
                </span>
              </div>

              <div className="relative min-w-[260px]">
                <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-[#94A3B8]" />
                <input
                  type="search"
                  placeholder="Cari nama produk atau kode SKU…"
                  value={vSearch}
                  onChange={(e) => {
                    setVSearch(e.target.value);
                    setVCurrentPage(1);
                  }}
                  className="h-9 w-full rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] pr-3 pl-8 text-[12.5px] focus:border-[#059669] focus:bg-white focus:outline-none"
                />
              </div>
            </div>

            <div className="overflow-x-auto">
              <table className="w-full border-collapse text-left text-[12.5px]">
                <thead>
                  <tr className="border-b border-[#EEF2F6] bg-[#F8FAFC] text-[11px] font-bold tracking-wider text-[#64748B] uppercase">
                    <th className="w-10 px-4 py-3">#</th>
                    <th className="px-4 py-3">Produk &amp; SKU Variasi</th>
                    <th className="px-4 py-3 text-right">HPP (COGS)</th>
                    <th className="w-40 px-4 py-3 text-center">Simulasi Harga Jual</th>
                    <th className="px-4 py-3 text-right">Iklan / Unit</th>
                    <th className="px-4 py-3 text-right">Revenue ({bulkQty}u)</th>
                    <th className="px-4 py-3 text-right">Total Biaya</th>
                    <th className="px-4 py-3 text-right">Laba Bersih</th>
                    <th className="px-4 py-3 text-center">Margin</th>
                    <th className="px-4 py-3 text-center">ROI</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#F1F5F9]">
                  {vLoading ? (
                    <tr>
                      <td colSpan={10} className="px-4 py-12 text-center text-[12.5px] text-[#64748B]">
                        Memuat daftar HPP variasi produk…
                      </td>
                    </tr>
                  ) : variationsData.length === 0 ? (
                    <tr>
                      <td colSpan={10} className="px-4 py-12 text-center text-[12.5px] text-[#64748B]">
                        Tidak ada variasi produk yang cocok dengan pencarian.
                      </td>
                    </tr>
                  ) : (
                    variationsData.map((item, idx) => {
                      const calc = calculateRowProfit(item);
                      const profitable = calc.profit >= 0;
                      const feeSum =
                        ((item.admin_fee_pct || 0) +
                          (item.promo_service_fee_pct || 0) +
                          (item.free_shipping_service_fee_pct || 0)) *
                        100;

                      return (
                        <tr key={String(item.id)} className="transition hover:bg-[#F8FAFC]">
                          <td className="px-4 py-3 font-mono text-[11.5px] text-[#94A3B8]">
                            {(vCurrentPage - 1) * vItemsPerPage + idx + 1}
                          </td>
                          <td className="px-4 py-3">
                            <p className="max-w-[260px] truncate font-bold text-[#0F172A]" title={item.name}>
                              {item.name}
                            </p>
                            <div className="mt-0.5 flex items-center gap-2 text-[11px] text-[#64748B]">
                              <span className="rounded bg-[#EFF6FF] px-1.5 py-0.5 font-mono font-bold text-[#1D4ED8]">
                                {item.variation_sku || "UTAMA"}
                              </span>
                              <span>Fee Platform {feeSum.toFixed(1)}%</span>
                            </div>
                          </td>
                          <td className="px-4 py-3 text-right font-mono font-semibold text-[#334155]">
                            {formatIDR(item.cogs || 0)}
                          </td>
                          <td className="px-4 py-2.5">
                            <div className="mx-auto flex h-8.5 w-36 items-center overflow-hidden rounded-lg border border-[#CBD5E1] bg-[#F8FAFC] focus-within:border-[#059669] focus-within:bg-white">
                              <span className="px-2 text-[11px] font-bold text-[#94A3B8]">Rp</span>
                              <input
                                type="text"
                                inputMode="numeric"
                                value={calc.hargaJual ? fmtNum(calc.hargaJual) : "0"}
                                onChange={(e) => {
                                  const raw = e.target.value.replace(/[^0-9]/g, "");
                                  const num = parseInt(raw, 10);
                                  handleVInputChange(item.id, Number.isNaN(num) ? 0 : num);
                                }}
                                className="h-full w-full bg-transparent pr-2.5 text-right font-mono text-[12px] font-bold text-[#0F172A] focus:outline-none"
                              />
                            </div>
                          </td>
                          <td className="px-4 py-3 text-right font-mono text-[#64748B]">
                            {formatIDR(Math.round(calc.hargaJual * (calc.iklan / 100)))}
                          </td>
                          <td className="px-4 py-3 text-right font-mono text-[#334155]">
                            {formatIDR(calc.revenue)}
                          </td>
                          <td className="px-4 py-3 text-right font-mono text-[#475569]">
                            {formatIDR(calc.totalBiaya)}
                          </td>
                          <td
                            className={cn(
                              "px-4 py-3 text-right font-mono font-extrabold",
                              profitable ? "text-[#059669]" : "text-[#DC2626]",
                            )}
                          >
                            {formatIDR(calc.profit)}
                          </td>
                          <td className="px-4 py-3 text-center">
                            <span
                              className={cn(
                                "inline-flex rounded-md border px-2 py-0.5 font-mono text-[11px] font-bold",
                                calc.margin >= targetMargin
                                  ? "border-[#A7F3D0] bg-[#ECFDF5] text-[#065F46]"
                                  : calc.margin >= 10
                                    ? "border-[#FDE68A] bg-[#FFFBEB] text-[#B45309]"
                                    : "border-[#FECACA] bg-[#FEF2F2] text-[#B91C1C]",
                              )}
                            >
                              {fmtPct(calc.margin)}%
                            </span>
                          </td>
                          <td className="px-4 py-3 text-center">
                            <span
                              className={cn(
                                "inline-flex rounded-md border px-2 py-0.5 font-mono text-[11px] font-bold",
                                calc.roi >= 25
                                  ? "border-[#A7F3D0] bg-[#ECFDF5] text-[#065F46]"
                                  : calc.roi >= 12
                                    ? "border-[#FDE68A] bg-[#FFFBEB] text-[#B45309]"
                                    : "border-[#FECACA] bg-[#FEF2F2] text-[#B91C1C]",
                              )}
                            >
                              {fmtPct(calc.roi)}%
                            </span>
                          </td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            </div>

            {/* Crisp Pagination Footer */}
            <div className="flex items-center justify-between border-t border-[#EEF2F6] bg-[#FAFBFD] px-4 py-3 text-[12px] text-[#64748B]">
              <span>
                Halaman <strong className="text-[#0F172A]">{vCurrentPage}</strong> dari{" "}
                <strong className="text-[#0F172A]">{totalPages}</strong> ({formatNumber(vTotalItems)} variasi SKU)
              </span>
              <div className="inline-flex items-center gap-1.5">
                <button
                  type="button"
                  disabled={vCurrentPage <= 1}
                  onClick={() => setVCurrentPage((p) => Math.max(1, p - 1))}
                  className="inline-flex h-8 items-center gap-1 rounded-lg border border-[#DCE3EE] bg-white px-2.5 font-semibold text-[#334155] hover:bg-[#F8FAFC] disabled:opacity-45"
                >
                  <ChevronLeft className="h-3.5 w-3.5" />
                  <span>Prev</span>
                </button>
                <button
                  type="button"
                  disabled={vCurrentPage >= totalPages}
                  onClick={() => setVCurrentPage((p) => Math.min(totalPages, p + 1))}
                  className="inline-flex h-8 items-center gap-1 rounded-lg border border-[#DCE3EE] bg-white px-2.5 font-semibold text-[#334155] hover:bg-[#F8FAFC] disabled:opacity-45"
                >
                  <span>Next</span>
                  <ChevronRight className="h-3.5 w-3.5" />
                </button>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

/** One order of `unitsPerOrder` units, laid out like the "Rincian Profit Bersih" popup of /finance. */
function OrderBreakdown({ model, price, hpp, unitsPerOrder }: { model: FinanceModel; price: number; hpp: number; unitsPerOrder: number }) {
  const c = financeCalc(model, price, hpp, Math.max(1, unitsPerOrder), Math.max(1, unitsPerOrder));
  const fees = marketplaceLines(c);
  const minus = (label: string, amount: number) => (
    <div className="flex items-center justify-between gap-3">
      <span className="flex items-center gap-1.5 text-slate-500">
        <span className="flex h-4 w-4 items-center justify-center rounded-full bg-rose-50 text-[11px] font-bold text-rose-500">−</span>
        {label}
      </span>
      <span className="font-mono font-semibold tabular-nums text-slate-700">{formatIDR(amount)}</span>
    </div>
  );
  return (
    <div className="overflow-hidden rounded-2xl border border-violet-100 bg-white">
      <div className="bg-gradient-to-r from-violet-700 via-violet-600 to-indigo-600 px-4 py-3 text-white">
        <p className="text-sm font-bold">Rincian Profit Bersih per Pesanan</p>
        <p className="text-[11px] text-violet-100">
          {formatNumber(unitsPerOrder)} unit × {formatIDR(price)} · dihitung seperti PROViO Finance
        </p>
      </div>
      <div className="space-y-2.5 px-4 py-3 text-xs">
        <div className="flex items-center justify-between gap-3">
          <span className="font-semibold text-slate-600">Penjualan bersih</span>
          <span className="font-mono font-bold tabular-nums text-emerald-700">{formatIDR(c.revenue)}</span>
        </div>
        <div className="my-1 border-t border-dashed border-slate-200" />
        {minus("HPP", c.cogs)}
        <div>
          {minus("Biaya marketplace", c.marketplace)}
          {fees.length > 0 && (
            <div className="mt-1.5 ml-2 space-y-1 border-l-2 border-slate-200 pl-3 text-[11px] text-slate-500">
              {fees.map((f) => (
                <div key={f.label} className="flex items-center justify-between gap-3">
                  <span>{f.label}</span>
                  <span className="font-mono tabular-nums">{formatIDR(f.value)}</span>
                </div>
              ))}
            </div>
          )}
        </div>
        {minus("Iklan produk ini", c.ads)}
        {c.opsOrder > 0 && minus("Biaya per pesanan", c.opsOrder)}
        {minus("Bagian gaji & biaya tetap", c.opsPct + c.fixed)}
        <p className="pl-5.5 text-[11px] leading-relaxed text-slate-500">
          {model.roas > 0
            ? `Iklan dengan ROAS ${model.roas.toLocaleString("id-ID")} termasuk PPN 11% (${formatIDR(c.adsTax)}).`
            : "Tanpa biaya iklan."}
        </p>
      </div>
      <div className="mx-4 mb-2 flex items-center justify-between gap-2 rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2.5 text-xs">
        <p className="font-bold text-slate-700">Total penghasilan</p>
        <p className="font-mono font-bold tabular-nums text-slate-800">{formatIDR(c.revenue - c.marketplace)}</p>
      </div>
      <div className="mx-4 mb-4 flex items-center justify-between gap-2 rounded-xl border border-emerald-100 bg-gradient-to-r from-emerald-50 to-teal-50 px-3.5 py-3">
        <div>
          <p className="text-[10px] font-extrabold tracking-[0.12em] text-emerald-800 uppercase">Profit bersih</p>
          <p className="mt-0.5 text-[10px] text-emerald-700">Penjualan − seluruh biaya</p>
        </div>
        <p className={cn("font-mono text-base font-extrabold tabular-nums", c.profit >= 0 ? "text-emerald-700" : "text-rose-600")}>{formatIDR(c.profit)}</p>
      </div>
    </div>
  );
}

type RateRow = {
  label: string;
  hint?: string;
  value: number;
  set: (v: number) => void;
  suffix?: string;
  money?: boolean;
  optional?: boolean; // hidden while 0, under "Tampilkan semua"
  min?: number;
  tone?: "bad";
};

/** A compact group of rates: label on the left, a small input on the right. */
function RateGroup({ title, total, rows, onEdit }: { title: string; total: string; rows: RateRow[]; onEdit: () => void }) {
  const [all, setAll] = useState(false);
  const hidden = rows.filter((r) => r.optional && !r.value);
  const shown = all ? rows : rows.filter((r) => !(r.optional && !r.value));
  return (
    <div className="border-t border-[#EEF2F6] py-3 first-of-type:border-t-0">
      <div className="mb-1.5 flex items-center justify-between gap-2">
        <p className="text-[11px] font-bold tracking-wide text-[#64748B] uppercase">{title}</p>
        <span className="font-mono text-[11.5px] font-bold text-[#0F172A]">{total}</span>
      </div>
      <div className="space-y-1.5">
        {shown.map((row) => (
          <label key={row.label} className="flex items-center justify-between gap-3">
            <span className="min-w-0">
              <span className="block text-[12.5px] text-[#334155]">{row.label}</span>
              {row.hint && <span className={cn("block text-[10.5px]", row.tone === "bad" ? "text-[#DC2626]" : "text-[#94A3B8]")}>{row.hint}</span>}
            </span>
            <span
              className={cn(
                "flex h-8 w-36 shrink-0 items-center overflow-hidden rounded-lg border bg-[#F8FAFC] focus-within:border-[#059669] focus-within:bg-white",
                row.tone === "bad" ? "border-[#FCA5A5]" : "border-[#DCE3EE]",
              )}
            >
              {row.money && <span className="pl-2 text-[11px] font-bold text-[#94A3B8]">Rp</span>}
              <RateInput row={row} onEdit={onEdit} />
              {row.suffix && <span className="pr-2 text-[11px] font-bold text-[#94A3B8]">{row.suffix}</span>}
            </span>
          </label>
        ))}
      </div>
      {hidden.length > 0 && (
        <button type="button" onClick={() => setAll((v) => !v)} className="mt-1.5 text-[11px] font-semibold text-[#059669] hover:underline">
          {all ? "Sembunyikan yang 0" : `Tampilkan semua (${hidden.length} lainnya bernilai 0)`}
        </button>
      )}
    </div>
  );
}

type PriceTarget = {
  id: string;
  channel: string;
  shop_name: string;
  product_name: string;
  variant_name: string;
  external_sku: string;
  image_url: string;
  price: number;
  status: string;
  connected: boolean;
  supported: boolean;
};

/** Confirms a new price, then sends it to the chosen marketplace listings of the SKU. */
function PriceUpdateDialog({
  sku,
  productName,
  initialPrice,
  evaluate,
  onClose,
}: {
  sku: string;
  productName: string;
  initialPrice: number;
  evaluate: (price: number) => { profit: number; margin: number; revenue: number };
  onClose: () => void;
}) {
  const { authFetch } = useAuth();
  const [targets, setTargets] = useState<PriceTarget[] | null>(null);
  const [loadError, setLoadError] = useState("");
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [price, setPrice] = useState(Math.round(initialPrice));
  const [step, setStep] = useState<"choose" | "confirm" | "sending" | "done">("choose");
  const [results, setResults] = useState<{ id: string; ok: boolean; error?: string }[]>([]);
  const [error, setError] = useState("");

  useEffect(() => {
    let alive = true;
    authFetch(`/api/v1/finance/price-targets?sku=${encodeURIComponent(sku)}`)
      .then(async (res) => {
        if (!res.ok) throw new Error("Listing marketplace tidak dapat dimuat");
        const body: { items: PriceTarget[] } = await res.json();
        if (!alive) return;
        setTargets(body.items ?? []);
        setPicked(new Set((body.items ?? []).filter((t) => t.supported && t.connected && t.status === "ACTIVE").map((t) => t.id)));
      })
      .catch((e: unknown) => alive && setLoadError(e instanceof Error ? e.message : "Listing marketplace tidak dapat dimuat"));
    return () => {
      alive = false;
    };
  }, [authFetch, sku]);

  const chosen = (targets ?? []).filter((t) => picked.has(t.id));
  const sim = evaluate(price);
  const bigChange = chosen.some((t) => t.price > 0 && Math.abs(price - t.price) / t.price > 0.3);

  async function send() {
    setStep("sending");
    setError("");
    try {
      const res = await authFetch("/api/v1/finance/price-update", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ sku, price, target_ids: chosen.map((t) => t.id) }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) {
        const apiMsg =
          typeof body?.error === "string"
            ? body.error
            : body?.error?.message || body?.message || "Harga gagal dikirim";
        setError(res.status === 403 ? "Anda tidak punya izin menjalankan update harga ke marketplace." : apiMsg);
        setStep("confirm");
        return;
      }
      setResults(body.results ?? []);
      setStep("done");
    } catch {
      setError("Koneksi terputus. Cek harga di marketplace sebelum mencoba lagi.");
      setStep("confirm");
    }
  }

  const nameOf = (id: string) => {
    const t = (targets ?? []).find((x) => x.id === id);
    return t ? `${t.channel} · ${t.shop_name}${t.variant_name && t.variant_name !== "Default" ? ` · ${t.variant_name}` : ""}` : id;
  };

  return (
    <div className="fixed inset-0 z-[130] flex items-center justify-center bg-slate-900/50 p-4" role="dialog" aria-modal="true" aria-label="Update harga ke marketplace">
      <div className="max-h-[90vh] w-full max-w-lg overflow-y-auto rounded-2xl bg-white shadow-2xl">
        <div className="flex items-start justify-between gap-3 border-b border-[#EEF2F6] px-5 py-4">
          <div className="min-w-0">
            <h3 className="text-[15px] font-bold text-[#0F172A]">{step === "confirm" || step === "sending" ? "Konfirmasi update harga" : "Update harga ke marketplace"}</h3>
            <p className="truncate text-[12px] text-[#64748B]">
              {productName} · <span className="font-mono">{sku}</span>
            </p>
          </div>
          <button type="button" onClick={onClose} disabled={step === "sending"} aria-label="Tutup" className="rounded-lg p-1 text-[#64748B] hover:bg-[#F1F5F9] disabled:opacity-40">
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="space-y-4 px-5 py-4 text-[12.5px]">
          {step === "choose" && (
            <>
              <label className="block">
                <span className="text-[11.5px] font-semibold text-[#334155]">Harga baru</span>
                <span className="mt-1 flex h-10 items-center overflow-hidden rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] focus-within:border-[#EE4D2D] focus-within:bg-white">
                  <span className="pl-3 text-[12px] font-bold text-[#64748B]">Rp</span>
                  <input
                    type="text"
                    inputMode="numeric"
                    value={price ? price.toLocaleString("id-ID") : ""}
                    onChange={(e) => {
                      const n = parseInt(e.target.value.replace(/[^0-9]/g, ""), 10);
                      setPrice(Number.isNaN(n) ? 0 : n);
                    }}
                    className="h-full min-w-0 flex-1 bg-transparent px-3 text-right font-mono text-[15px] font-bold text-[#0F172A] focus:outline-none"
                  />
                </span>
                <span className={cn("mt-1 block text-[11.5px]", sim.profit < 0 ? "text-[#DC2626]" : "text-[#059669]")}>
                  Per pesanan: profit {formatIDR(sim.profit)} · margin {fmtPct(sim.margin)}% (hitungan Finance)
                </span>
              </label>

              <div>
                <p className="mb-1.5 text-[11.5px] font-semibold text-[#334155]">Listing yang diperbarui</p>
                {loadError && <p className="text-[#DC2626]">{loadError}</p>}
                {!targets && !loadError && <p className="text-[#64748B]">Memuat listing…</p>}
                {targets && targets.length === 0 && (
                  <p className="rounded-xl bg-[#FFFBEB] px-3 py-2 text-[#92400E]">SKU ini belum terhubung ke listing marketplace. Petakan dulu di Sync Hub › SKU Mapping.</p>
                )}
                <div className="space-y-1.5">
                  {(targets ?? []).map((t) => {
                    const disabled = !t.supported || !t.connected;
                    const diff = t.price > 0 ? ((price - t.price) / t.price) * 100 : 0;
                    return (
                      <label
                        key={t.id}
                        className={cn(
                          "flex items-center gap-2.5 rounded-xl border px-3 py-2",
                          disabled ? "border-[#EEF2F6] opacity-60" : picked.has(t.id) ? "border-[#FDBA74] bg-[#FFF7ED]" : "border-[#E2E8F0]",
                        )}
                      >
                        <input
                          type="checkbox"
                          disabled={disabled}
                          checked={picked.has(t.id)}
                          onChange={() =>
                            setPicked((old) => {
                              const next = new Set(old);
                              if (!next.delete(t.id)) next.add(t.id);
                              return next;
                            })
                          }
                          className="h-4 w-4 accent-[#EE4D2D]"
                        />
                        <span className="min-w-0 flex-1">
                          <span className="block truncate font-semibold text-[#0F172A]">
                            {t.channel} · {t.shop_name}
                          </span>
                          <span className="block truncate text-[11px] text-[#64748B]">
                            {t.variant_name && t.variant_name !== "Default" ? `${t.variant_name} · ` : ""}
                            {t.external_sku || "tanpa SKU"}
                            {!t.supported ? " · update harga belum didukung" : !t.connected ? " · toko belum terhubung" : t.status !== "ACTIVE" ? ` · ${t.status}` : ""}
                          </span>
                        </span>
                        <span className="shrink-0 text-right font-mono text-[11.5px]">
                          <span className="block text-[#94A3B8] line-through">{t.price > 0 ? formatIDR(t.price) : "—"}</span>
                          <span className="block font-bold text-[#0F172A]">{formatIDR(price)}</span>
                          {t.price > 0 && (
                            <span className={cn("block text-[10.5px]", diff >= 0 ? "text-[#059669]" : "text-[#DC2626]")}>
                              {diff >= 0 ? "+" : ""}
                              {diff.toFixed(1)}%
                            </span>
                          )}
                        </span>
                      </label>
                    );
                  })}
                </div>
              </div>
            </>
          )}

          {(step === "confirm" || step === "sending") && (
            <>
              <div className="rounded-xl border border-[#FDBA74] bg-[#FFF7ED] px-3.5 py-3">
                <p className="font-semibold text-[#9A3412]">
                  Harga {formatIDR(price)} akan langsung berlaku di {chosen.length} listing:
                </p>
                <ul className="mt-1.5 list-disc space-y-0.5 pl-5 text-[#7C2D12]">
                  {chosen.map((t) => (
                    <li key={t.id}>
                      {nameOf(t.id)} ({t.price > 0 ? `${formatIDR(t.price)} → ` : ""}
                      {formatIDR(price)})
                    </li>
                  ))}
                </ul>
              </div>
              <ul className="list-disc space-y-1 pl-5 text-[12px] text-[#475569]">
                <li>Harga dikirim sebagai harga normal (sebelum diskon). Kalau produk sedang ikut promo atau diskon toko, pembeli tetap membayar harga promo.</li>
                <li>Perubahan tercatat di audit log atas nama Anda.</li>
                {sim.profit < 0 && <li className="font-semibold text-[#DC2626]">Dengan harga ini produk rugi {formatIDR(-sim.profit)} per pesanan menurut hitungan Finance.</li>}
                {bigChange && <li className="font-semibold text-[#B45309]">Harga berubah lebih dari 30% dari harga listing sekarang. Pastikan angkanya benar.</li>}
              </ul>
              {error && <p className="rounded-xl bg-[#FEF2F2] px-3 py-2 text-[#B91C1C]">{error}</p>}
            </>
          )}

          {step === "done" && (
            <div className="space-y-1.5">
              {results.map((r) => (
                <div key={r.id} className={cn("flex items-start gap-2 rounded-xl px-3 py-2", r.ok ? "bg-[#ECFDF5] text-[#065F46]" : "bg-[#FEF2F2] text-[#B91C1C]")}>
                  {r.ok ? <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0" /> : <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />}
                  <span>
                    <strong>{nameOf(r.id)}</strong>
                    <span className="block text-[11.5px]">{r.ok ? `Harga diperbarui ke ${formatIDR(price)}` : r.error}</span>
                  </span>
                </div>
              ))}
            </div>
          )}
        </div>

        <div className="flex justify-end gap-2 border-t border-[#EEF2F6] px-5 py-3">
          {step === "choose" && (
            <>
              <button type="button" onClick={onClose} className="h-9 rounded-xl border border-[#DCE3EE] px-4 text-[12.5px] font-semibold text-[#334155] hover:bg-[#F8FAFC]">
                Batal
              </button>
              <button
                type="button"
                disabled={chosen.length === 0 || price < 100}
                onClick={() => setStep("confirm")}
                className="h-9 rounded-xl bg-[#EE4D2D] px-4 text-[12.5px] font-semibold text-white hover:bg-[#D73211] disabled:opacity-50"
              >
                Lanjut ({chosen.length} listing)
              </button>
            </>
          )}
          {(step === "confirm" || step === "sending") && (
            <>
              <button
                type="button"
                disabled={step === "sending"}
                onClick={() => setStep("choose")}
                className="h-9 rounded-xl border border-[#DCE3EE] px-4 text-[12.5px] font-semibold text-[#334155] hover:bg-[#F8FAFC] disabled:opacity-50"
              >
                Kembali
              </button>
              <button
                type="button"
                disabled={step === "sending"}
                onClick={send}
                className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#EE4D2D] px-4 text-[12.5px] font-semibold text-white hover:bg-[#D73211] disabled:opacity-60"
              >
                {step === "sending" ? "Mengirim…" : `Ya, update ${chosen.length} listing`}
              </button>
            </>
          )}
          {step === "done" && (
            <button type="button" onClick={onClose} className="h-9 rounded-xl bg-[#0F172A] px-4 text-[12.5px] font-semibold text-white">
              Selesai
            </button>
          )}
        </div>
      </div>
    </div>
  );
}

/** Number input that keeps what is typed (e.g. "8," on the way to "8,5") until it is a number. */
function RateInput({ row, onEdit }: { row: RateRow; onEdit: () => void }) {
  const format = (v: number) => (row.money ? Math.round(v || 0).toLocaleString("id-ID") : String(v ?? 0).replace(".", ","));
  const [text, setText] = useState(format(row.value));
  const [focused, setFocused] = useState(false);
  useEffect(() => {
    if (!focused) setText(format(row.value));
    // eslint-disable-next-line react-hooks/exhaustive-deps -- reformat only when the value changes from outside
  }, [row.value, focused]);
  return (
    <input
      type="text"
      inputMode="decimal"
      value={text}
      onFocus={() => setFocused(true)}
      onBlur={() => {
        setFocused(false);
        setText(format(row.value));
      }}
      onChange={(e) => {
        const raw = e.target.value;
        setText(raw);
        onEdit();
        if (row.money) {
          const n = parseInt(raw.replace(/[^0-9]/g, ""), 10);
          row.set(Number.isNaN(n) ? 0 : n);
        } else {
          const n = parseFloat(raw.replace(/\s/g, "").replace(",", "."));
          row.set(Number.isNaN(n) ? 0 : Math.max(row.min ?? 0, n));
        }
      }}
      className="h-full min-w-0 flex-1 bg-transparent px-2 text-right font-mono text-[12.5px] font-semibold text-[#0F172A] focus:outline-none"
    />
  );
}
