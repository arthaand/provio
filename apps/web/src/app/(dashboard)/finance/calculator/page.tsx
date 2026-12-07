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
  Percent,
  Search,
  Sparkles,
  Store,
  Target,
  TrendingUp,
  Wand2,
  X,
} from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";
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
  const [bulkBiayaPesanan, setBulkBiayaPesanan] = useState(1250);
  const [bulkIklan, setBulkIklan] = useState(0);
  const [bulkOps, setBulkOps] = useState(0);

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
    const q = bulkQty;
    const ik = itemInputs.iklan ?? bulkIklan;
    const op = bulkOps;

    const rev = hj * q;
    const totalCogs = (item.cogs || 0) * q;
    const adminF = rev * (item.admin_fee_pct || 0);
    const promoF = rev * (item.promo_service_fee_pct || 0);
    const ongkirF = rev * (item.free_shipping_service_fee_pct || 0);
    const processingF = bulkBiayaPesanan * q;
    const totalIklan = hj * (ik / 100) * q;
    const totalOps = op * q;

    const totalBiaya = totalCogs + adminF + promoF + ongkirF + processingF + totalIklan + totalOps;
    const profit = rev - totalBiaya;
    const margin = rev > 0 ? (profit / rev) * 100 : 0;
    const roi = totalBiaya > 0 ? (profit / totalBiaya) * 100 : 0;

    return {
      hargaJual: hj,
      iklan: ik,
      revenue: rev,
      totalBiaya,
      profit,
      margin,
      roi,
    };
  }

  // ---- Single SKU Autocomplete & Simulation State ----
  const [searchQuery, setSearchQuery] = useState("");
  const [searchResults, setSearchResults] = useState<ProductCostRow[]>([]);
  const [isSearching, setIsSearching] = useState(false);
  const [showDropdown, setShowDropdown] = useState(false);
  const [selectedProduct, setSelectedProduct] = useState<ProductCostRow | null>(null);

  const [hargaJual, setHargaJual] = useState(0);
  const [hargaCogs, setHargaCogs] = useState(0);
  const [minQty, setMinQty] = useState(1);
  const [qty, setQty] = useState(100);
  const [biayaAdmin, setBiayaAdmin] = useState(0);
  const [biayaPromo, setBiayaPromo] = useState(0);
  const [biayaOngkir, setBiayaOngkir] = useState(0);
  const [biayaIklan, setBiayaIklan] = useState(0);
  const [biayaPesanan, setBiayaPesanan] = useState(0);
  const [biayaOps, setBiayaOps] = useState(0);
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

  function selectProduct(prod: ProductCostRow) {
    setSelectedProduct(prod);
    setSearchQuery(prod.name);
    setShowDropdown(false);
    if (prod.cogs !== undefined && prod.cogs !== null) {
      setHargaCogs(prod.cogs);
      if (hargaJual === 0 && prod.cogs > 0) {
        setHargaJual(Math.round(prod.cogs * 1.5));
      }
    }
    if (prod.admin_fee_pct !== undefined && prod.admin_fee_pct !== null) {
      setBiayaAdmin(Math.round(prod.admin_fee_pct * 100 * 100) / 100);
    }
    if (prod.promo_service_fee_pct !== undefined && prod.promo_service_fee_pct !== null) {
      setBiayaPromo(Math.round(prod.promo_service_fee_pct * 100 * 100) / 100);
    }
    if (prod.free_shipping_service_fee_pct !== undefined && prod.free_shipping_service_fee_pct !== null) {
      setBiayaOngkir(Math.round(prod.free_shipping_service_fee_pct * 100 * 100) / 100);
    }
  }

  function clearSelectedProduct() {
    setSelectedProduct(null);
    setSearchQuery("");
    setSearchResults([]);
  }

  const scenarioMultiplier: Record<ScenarioKey, number> = { base: 1, optimis: 1.2, pesimis: 0.8 };
  const scenarioQty = Math.max(1, Math.round(qty * scenarioMultiplier[scenario]));

  const revenue = hargaJual * scenarioQty;
  const totalCogs = hargaCogs * scenarioQty;
  const adminFee = revenue * (biayaAdmin / 100);
  const promoFee = revenue * (biayaPromo / 100);
  const ongkirFee = revenue * (biayaOngkir / 100);
  const totalIklan = biayaIklan * scenarioQty;
  const totalPesanan = biayaPesanan * (scenarioQty / Math.max(1, minQty));
  const totalOps = biayaOps * scenarioQty;
  const totalBiaya = totalCogs + adminFee + promoFee + ongkirFee + totalIklan + totalPesanan + totalOps;
  const profit = revenue - totalBiaya;
  const marginPct = revenue > 0 ? (profit / revenue) * 100 : 0;
  const roi = totalBiaya > 0 ? (profit / totalBiaya) * 100 : 0;
  const roas = totalIklan > 0 ? revenue / totalIklan : 0;
  const returnOnCogs = totalCogs > 0 ? (profit / totalCogs) * 100 : 0;

  const totalPlatformPct = biayaAdmin + biayaPromo + biayaOngkir;
  const ratePlatform = totalPlatformPct / 100;
  const fixedCostPerUnit = hargaCogs + biayaIklan + biayaOps + biayaPesanan / Math.max(1, minQty);
  const divisor = 1 - ratePlatform - targetMargin / 100;
  const hargaTargetMargin = divisor > 0 ? Math.ceil(fixedCostPerUnit / divisor) : 0;

  const costBars = [
    { label: "HPP / Harga Pokok (COGS)", value: totalCogs, barClass: "bg-[#0F172A]" },
    { label: "Biaya Admin Marketplace", value: adminFee, barClass: "bg-[#0284C7]" },
    { label: "Biaya Layanan Promo", value: promoFee, barClass: "bg-[#D97706]" },
    { label: "Subsidi Gratis Ongkir", value: ongkirFee, barClass: "bg-[#7C3AED]" },
    { label: "Alokasi Biaya Iklan", value: totalIklan, barClass: "bg-[#DC2626]" },
    { label: "Biaya Proses per Pesanan", value: totalPesanan, barClass: "bg-[#DB2777]" },
    { label: "Biaya Operasional Internal", value: totalOps, barClass: "bg-[#059669]" },
  ].map((c) => ({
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
                            setBiayaIklan(Math.round(calcResult));
                            setShowMiniCalc(false);
                          }}
                          className="rounded-lg bg-[#FFFBEB] py-1 text-[11px] font-semibold text-[#B45309] hover:bg-[#FEF3C7]"
                        >
                          Salin ke Biaya Iklan / Unit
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
                    label="Harga Jual / Unit"
                    value={hargaJual}
                    onChange={setHargaJual}
                    hint="Harga jual bersih ke pembeli"
                  />
                  <CalcField
                    label="HPP (COGS) / Unit"
                    value={hargaCogs}
                    onChange={setHargaCogs}
                    hint="Modal pokok produk per unit"
                  />
                  <CalcField
                    label="Min. Qty / Pesanan"
                    value={minQty}
                    onChange={(v) => {
                      const next = Math.max(1, Math.round(v));
                      setMinQty(next);
                      if (qty < next) setQty(next);
                    }}
                    prefix=""
                    suffix="unit"
                    min={1}
                  />
                  <CalcField
                    label="Estimasi Volume"
                    value={qty}
                    onChange={(v) => setQty(Math.max(minQty, Math.round(v)))}
                    prefix=""
                    suffix="unit"
                    min={minQty}
                  />
                </div>
              </div>

              {/* 2. Platform & Operational Fees Card */}
              <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
                <div className="mb-3.5 flex items-center justify-between">
                  <div>
                    <h2 className="text-[14px] font-bold text-[#0F172A]">2. Potongan Platform &amp; Operasional</h2>
                    <p className="text-[11.5px] text-[#64748B]">Komisi marketplace, alokasi iklan, &amp; packing</p>
                  </div>
                  <span className="inline-flex items-center gap-1 rounded-lg bg-[#F1F5F9] px-2.5 py-1 font-mono text-[11px] font-bold text-[#334155]">
                    <Percent className="h-3 w-3 text-[#059669]" />
                    Fee {fmtPct(totalPlatformPct)}%
                  </span>
                </div>

                <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                  <CalcField label="Biaya Admin" value={biayaAdmin} onChange={setBiayaAdmin} prefix="" suffix="%" />
                  <CalcField label="Layanan Promo" value={biayaPromo} onChange={setBiayaPromo} prefix="" suffix="%" />
                  <CalcField label="Subsidi Ongkir" value={biayaOngkir} onChange={setBiayaOngkir} prefix="" suffix="%" />
                </div>

                <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-3">
                  <CalcField
                    label="Iklan / Unit"
                    value={biayaIklan}
                    onChange={setBiayaIklan}
                    hint="Budget iklan ÷ unit"
                  />
                  <CalcField
                    label="Biaya / Pesanan"
                    value={biayaPesanan}
                    onChange={setBiayaPesanan}
                    hint="Processing fee"
                  />
                  <CalcField
                    label="Ops / Unit"
                    value={biayaOps}
                    onChange={setBiayaOps}
                    hint="Packing & SDM"
                  />
                </div>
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
                  hint="Memperhitungkan proporsi potongan % marketplace yang ikut naik seiring harga jual"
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
                    {totalIklan > 0 ? `${roas.toFixed(2)}x` : "—"}
                  </p>
                  <span className="text-[10.5px] text-[#94A3B8]">Revenue ÷ Biaya Iklan</span>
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
                    {formatIDR((profit / scenarioQty) * minQty)}
                  </p>
                  <span className="text-[10.5px] text-[#94A3B8]">Min. {minQty} unit/order</span>
                </div>
              </div>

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
                        const rev = hj * scenarioQty;
                        const adminF = rev * (biayaAdmin / 100);
                        const promoF = rev * (biayaPromo / 100);
                        const ongkirF = rev * (biayaOngkir / 100);
                        const tb =
                          totalCogs +
                          adminF +
                          promoF +
                          ongkirF +
                          totalIklan +
                          totalOps +
                          biayaPesanan * (scenarioQty / Math.max(1, minQty));
                        const pft = rev - tb;
                        const mgn = rev > 0 ? (pft / rev) * 100 : 0;
                        const r = tb > 0 ? (pft / tb) * 100 : 0;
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
                  Uji markup harga terhadap HPP dan estimasi biaya lintas seluruh variasi SKU sekaligus.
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
                label="Alokasi Iklan"
                value={bulkIklan}
                onChange={setBulkIklan}
                prefix=""
                suffix="%"
              />
              <CalcField
                label="Biaya / Pesanan"
                value={bulkBiayaPesanan}
                onChange={setBulkBiayaPesanan}
              />
              <CalcField
                label="Biaya Ops / Unit"
                value={bulkOps}
                onChange={setBulkOps}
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
