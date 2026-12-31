"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  Activity,
  ArrowRight,
  ArrowDownRight,
  ArrowUpRight,
  BarChart3,
  Calculator,
  Check,
  CheckCircle2,
  Coins,
  ExternalLink,
  FileSpreadsheet,
  Landmark,
  Loader2,
  PackageSearch,
  Receipt,
  Save,
  Search,
  Scale,
  Sparkles,
  Store,
  ShoppingCart,
  TrendingUp,
  Volume2,
  VolumeX,
  Wallet,
  X,
} from "lucide-react";
import { playProfitSound, profitMessage, profitSoundEnabled, setProfitPopupActive, setProfitSoundEnabled, unlockProfitSound } from "@/features/finance/profit-sound";
import Link from "next/link";
import { createPortal } from "react-dom";
import { useEffect, useMemo, useRef, useState } from "react";
import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import {
  dateRangeBounds,
  DateRangeSelect,
  type DateRangeValue,
} from "@/components/enterprise/date-range-filter";
import {
  EnterprisePageHeader,
} from "@/components/enterprise/enterprise-ui";
import { api, errorMessage } from "@/lib/api/client";
import { useLocale } from "@/lib/i18n";
import { useSession } from "@/lib/auth/session";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn, formatNumber } from "@/lib/utils/format";
import { useResponsiveDateRange } from "@/features/dashboard/use-responsive-date-range";

type DailyFinancePoint = {
  date: string;
  orders: number;
  net_sales: number;
  settled_escrow: number;
  marketplace_fees: number;
  cogs: number;
  ad_spend: number;
  operating_costs: number;
  net_profit: number;
};

type CategorySpend = {
  category_id: number;
  category_name: string;
  rule_impact: number;
  expense_total: number;
  total_amount: number;
};

type MissingHPPItem = {
  variant_id: string;
  product_id: string;
  sku: string;
  external_sku: string;
  product_name: string;
  variation_name: string;
  mapping_status: "MAPPED" | "UNMAPPED" | string;
  orders_count: number;
  units_sold: number;
  avg_selling_price: number;
  revenue_amount: number;
  last_po_unit_cost: number;
  can_edit: boolean;
};

type FinanceOverview = {
  from: string;
  to: string;
  days: number;
  available_months?: string[];
  total_orders: number;
  total_units: number;
  gross_sales: number;
  seller_discounts: number;
  net_sales: number;
  buyer_paid_total: number;
  confirmed_escrow: number;
  estimated_pending_escrow: number;
  confirmed_orders_count: number;
  pending_settlement_orders: number;
  commission_fees: number;
  service_fees: number;
  transaction_fees: number;
  shipping_net_cost: number;
  return_shipping_cost: number;
  processing_fees: number;
  tax_withheld: number;
  affiliate_fees: number;
  shipping_program_fees: number;
  seller_vouchers: number;
  other_charges: number;
  ads_topup: number;
  unitemised_orders: number;
  refund_total: number;
  /** In return (TO_RETURN), refund not posted by Shopee yet: taken off the sales already. */
  returning_total?: number;
  returning_orders?: number;
  total_marketplace_fees: number;
  platform_take_rate_pct: number;
  cogs: number;
  gross_profit: number;
  /** Including ad_tax. */
  ad_spend: number;
  ad_tax: number;
  configured_cost_rules_amt: number;
  active_cost_rules_count: number;
  posted_expenses_amt: number;
  posted_expenses_count: number;
  asset_depreciation_amt?: number;
  asset_maintenance_amt?: number;
  loan_interest_penalty_amt?: number;
  net_operating_profit: number;
  net_margin_pct: number;
  /** Deductions Shopee will still make; not in the figures above. */
  upcoming?: { orders: number; affiliate: number; shipping_program: number; sample: number };
  /** Seller Center's sales for the same days and what separates it from net_sales. */
  shopee_sales?: {
    orders: number;
    sales: number;
    cancelled: number;
    cancelled_orders: number;
    reasons: { reason: string; orders: number; amount: number }[];
    other_channels: number;
    other_orders: number;
    adjustment: number;
  };
  missing_hpp_skus_count: number;
  missing_hpp_units_count: number;
  missing_hpp_orders_count: number;
  missing_hpp_revenue: number;
  missing_hpp_items: MissingHPPItem[];
  daily_trend: DailyFinancePoint[];
  category_breakdown: CategorySpend[];
};

type ProfitSettlement = {
  order_id: string;
  external_order_sn: string;
  order_date: string;
  store_name: string;
  channel: string;
  shop_name: string;
  product_names: string[];
  buyer_paid_amount: number;
  expected_net_payout: number;
  profit_contribution: number;
  net_sales: number;
  cogs: number;
  marketplace_fees: number;
  order_status: string;
  commission_fee: number;
  service_fee: number;
  transaction_fee: number;
  shipping_fee: number;
  shipping_rebate: number;
  return_shipping_fee: number;
  /** Includes the five below it. */
  other_charges: number;
  processing_fee: number;
  tax_withheld: number;
  affiliate_fee: number;
  shipping_program_fee: number;
  seller_voucher: number;
  allocated_ad_spend: number;
  /** That day's ad spend on the order's products, shared by that many orders. */
  ad_product_spend: number;
  ad_product_orders: number;
  allocated_operating_costs: number;
  /** The part of them charged per order, such as packing. */
  per_order_costs: number;
  missing_hpp: boolean;
  verification_status: string;
};

/** Net profit per rupiah spent on goods, e.g. "45,9%"; "–" when no cost is known. */
function returnOnHPP(profit: number, cogs: number): string {
  if (!(cogs > 0)) return "–";
  return `${((profit / cogs) * 100).toLocaleString("id-ID", { minimumFractionDigits: 1, maximumFractionDigits: 1 })}%`;
}

/** What marketplace_fees of an order consists of, under the names the P&L uses. */
type Translate = (idText: string, enText: string, params?: Record<string, string | number>) => string;

function orderFees(row: ProfitSettlement, t: Translate): { label: string; value: number }[] {
  const other =
    row.other_charges - row.processing_fee - row.tax_withheld - row.affiliate_fee - row.shipping_program_fee - row.seller_voucher;
  return [
    { label: t("Biaya Administrasi", "Admin Fee"), value: row.commission_fee },
    { label: t("Biaya Layanan (program)", "Service Fee (programme)"), value: row.service_fee },
    { label: t("Biaya Transaksi (pembayaran)", "Transaction Fee (payment)"), value: row.transaction_fee },
    { label: t("Ongkir ditanggung seller", "Shipping paid by seller"), value: Math.max(0, row.shipping_fee - row.shipping_rebate) },
    { label: t("Ongkir Retur", "Return Shipping"), value: row.return_shipping_fee },
    { label: t("Komisi Affiliate", "Affiliate Commission"), value: row.affiliate_fee },
    { label: t("Program Hemat Biaya Kirim", "Shipping Saver Programme"), value: row.shipping_program_fee },
    { label: t("Proses Pesanan", "Order Processing"), value: row.processing_fee },
    { label: t("Pajak", "Tax"), value: row.tax_withheld },
    { label: t("Voucher Toko", "Store Voucher"), value: row.seller_voucher },
    { label: other < 0 ? t("Kompensasi & penyesuaian", "Compensation & adjustments") : t("Biaya Lainnya", "Other Fees"), value: other },
  ].filter((f) => Math.abs(f.value) >= 1);
}

/** Shopee charges these only days after the sale, so an open order may still get them. */
function feesToCome(row: ProfitSettlement, t: Translate): string[] {
  if (!row.channel.toLowerCase().includes("shopee") || row.order_status === "COMPLETED" || row.order_status === "TO_RETURN") return [];
  return [...(row.affiliate_fee ? [] : [t("Komisi Affiliate", "Affiliate Commission")]), ...(row.shipping_program_fee ? [] : [t("Program Hemat Biaya Kirim", "Shipping Saver Programme")])];
}

type ProfitSettlementPage = {
  items: ProfitSettlement[];
  total: number;
  ad_spend: number;
  /** Spent on products nobody ordered that day: part of the period's costs, of no order. */
  ads_without_orders: number;
};

const CANCEL_REASONS_EN: Record<string, string> = {
  OUT_OF_STOCK: "Out of stock",
  NOT_SHIPPED: "Not shipped on time",
  BUYER: "Cancelled by buyer",
  FAILED_DELIVERY: "Delivery failed or parcel lost",
  OTHER: "Other",
};

const CANCEL_REASONS: Record<string, string> = {
  OUT_OF_STOCK: "Stok habis",
  NOT_SHIPPED: "Tidak dikirim tepat waktu",
  BUYER: "Dibatalkan pembeli",
  FAILED_DELIVERY: "Gagal kirim atau paket hilang",
  OTHER: "Lainnya",
};

/** Why Seller Center shows more sales than PROViO does. */
function ShopeeSalesBox({ sales, refund, net }: { sales: NonNullable<FinanceOverview["shopee_sales"]>; refund: number; net: number }) {
  const { t, locale } = useLocale();
  const ours = sales.reasons.filter((r) => r.reason === "OUT_OF_STOCK" || r.reason === "NOT_SHIPPED");
  const line = "flex items-center justify-between gap-2";
  return (
    <div className="mt-2 rounded-xl border border-[#E2E8F0] px-3 py-2.5 text-[12.5px] text-[#475569]">
      <p className="mb-1 font-bold text-[#0F172A]">{t("Cocokkan dengan Shopee", "Match with Shopee")}</p>
      <div className={line}>
        <span>{t("Penjualan versi Shopee ({n} pesanan)", "Sales per Shopee ({n} orders)", { n: formatNumber(sales.orders) })}</span>
        <span className="shrink-0 font-mono">{formatIDR(sales.sales)}</span>
      </div>
      <div className={cn(line, "mt-0.5")}>
        <span>{t("Pesanan batal ({n} pesanan)", "Cancelled orders ({n} orders)", { n: formatNumber(sales.cancelled_orders) })}</span>
        <span className="shrink-0 font-mono">{formatIDR(-sales.cancelled || 0)}</span>
      </div>
      {sales.reasons.map((r) => (
        <div key={r.reason} className={cn(line, "mt-0.5 pl-3 text-[12px] text-[#64748B]")}>
          <span>
            {(locale === "en" ? CANCEL_REASONS_EN : CANCEL_REASONS)[r.reason] ?? r.reason} ({formatNumber(r.orders)})
          </span>
          <span className="shrink-0 font-mono">{formatIDR(-r.amount || 0)}</span>
        </div>
      ))}
      {sales.other_orders > 0 && (
        <div className={cn(line, "mt-0.5")}>
          <span>{t("Penjualan di luar Shopee ({n} pesanan)", "Sales outside Shopee ({n} orders)", { n: formatNumber(sales.other_orders) })}</span>
          <span className="shrink-0 font-mono">{formatIDR(sales.other_channels)}</span>
        </div>
      )}
      {Math.abs(sales.adjustment) >= 1 && (
        <div className={cn(line, "mt-0.5")}>
          <span>{t("Diskon tingkat pesanan & penyesuaian", "Order-level discounts & adjustments")}</span>
          <span className="shrink-0 font-mono">{formatIDR(sales.adjustment)}</span>
        </div>
      )}
      <div className={cn(line, "mt-0.5")}>
        <span>{t("Refund & retur dalam proses", "Refunds & returns in progress")}</span>
        <span className="shrink-0 font-mono">{formatIDR(-refund || 0)}</span>
      </div>
      <div className={cn(line, "mt-1.5 font-bold text-[#0F172A]")}>
        <span>{t("Penjualan Bersih PROViO", "PROViO Net Sales")}</span>
        <span className="shrink-0 font-mono">{formatIDR(net)}</span>
      </div>
      {ours.length > 0 && (
        <p className="mt-1.5 text-[11.5px] leading-relaxed text-[#B45309]">
          {t("{n} pesanan senilai {amount} batal karena stok habis atau terlambat dikirim.", "{n} orders worth {amount} were cancelled for being out of stock or shipped late.", {
            n: formatNumber(ours.reduce((n, r) => n + r.orders, 0)),
            amount: formatIDR(ours.reduce((n, r) => n + r.amount, 0)),
          })}
        </p>
      )}
      <p className="mt-1.5 text-[11.5px] leading-relaxed text-[#64748B]">
        {t(
          "Shopee ikut menghitung pesanan yang sudah dibayar atau COD lalu batal. Samakan tanggalnya saat membandingkan: “30 hari terakhir” di Shopee berakhir kemarin, di PROViO termasuk hari ini.",
          "Shopee also counts orders that were paid or COD and then cancelled. Match the dates when comparing: “last 30 days” on Shopee ends yesterday, on PROViO it includes today.",
        )}
      </p>
    </div>
  );
}

export default function FinanceOverviewPage() {
  const { t } = useLocale();
  const me = useSession();
  const queryClient = useQueryClient();
  const { activeStore, selectedStoreScope, setSelectedStoreScope, visibleStores, canViewAllStores } = useSellerStores();
  const [dateRange, setDateRange] = useResponsiveDateRange("TODAY");
  const dateRangeStorageKey = `provio_finance_date_range:${me.user_id}`;
  const bounds = useMemo(() => dateRangeBounds(dateRange), [dateRange]);

  useEffect(() => {
    try {
      const fromURL = new URL(window.location.href).searchParams.get("date_range");
      if (fromURL) {
        setDateRange(fromURL);
        window.sessionStorage.setItem(dateRangeStorageKey, fromURL);
        return;
      }
      const saved = window.sessionStorage.getItem(dateRangeStorageKey);
      if (saved) {
        setDateRange(saved);
        const url = new URL(window.location.href);
        url.searchParams.set("date_range", saved);
        window.history.replaceState(window.history.state, "", url);
      }
    } catch {
      // Keep the in-memory default if browser storage is unavailable.
    }
  }, [dateRangeStorageKey, setDateRange]);

  function changeDateRange(value: DateRangeValue) {
    setDateRange(value);
    try {
      window.sessionStorage.setItem(dateRangeStorageKey, value);
    } catch {
      // The selection still applies for the current page session.
    }
    const url = new URL(window.location.href);
    url.searchParams.set("date_range", value);
    window.history.replaceState(window.history.state, "", url);
  }

  const [missingDrawerOpen, setMissingDrawerOpen] = useState(false);
  const [feeDetailKey, setFeeDetailKey] = useState<"affiliate" | "program" | null>(null);
  const [profitDialogOpen, setProfitDialogOpen] = useState(false);
  const [profitChartPeriod, setProfitChartPeriod] = useState<"Hari" | "Minggu" | "Bulan">("Hari");
  const periodLabel = (p: "Hari" | "Minggu" | "Bulan") => (p === "Hari" ? t("Hari", "Day") : p === "Minggu" ? t("Minggu", "Week") : t("Bulan", "Month"));
  const [profitTransactionSearch, setProfitTransactionSearch] = useState("");
  const [profitHover, setProfitHover] = useState<{ row: ProfitSettlement; left: number; top: number } | null>(null);
  const profitHoverTimeout = useRef<number | null>(null);
  const [animatedProfit, setAnimatedProfit] = useState(0);
  const [profitDelta, setProfitDelta] = useState<number | null>(null);
  const [profitDeltaTitle, setProfitDeltaTitle] = useState("");
  const [soundOn, setSoundOn] = useState(true);
  useEffect(() => setSoundOn(profitSoundEnabled()), []);
  // The app-wide watcher stays quiet while this popup announces changes itself.
  useEffect(() => {
    setProfitPopupActive(profitDialogOpen);
    return () => setProfitPopupActive(false);
  }, [profitDialogOpen]);
  const soundOnRef = useRef(true);
  soundOnRef.current = soundOn;
  const lastProfitValue = useRef<number | null>(null);
  const animatedProfitValue = useRef(0);
  const [missingSearch, setMissingSearch] = useState("");
  const [missingFilter, setMissingFilter] = useState<"ALL" | "MAPPED" | "UNMAPPED">("ALL");
  const [hppDrafts, setHppDrafts] = useState<Record<string, string>>({});
  const [savingRowKey, setSavingRowKey] = useState<string | null>(null);
  const [hppFeedback, setHppFeedback] = useState<{ tone: "ok" | "err"; text: string } | null>(null);

  const storeParam =
    selectedStoreScope === "NONE"
      ? "00000000-0000-0000-0000-000000000000"
      : selectedStoreScope !== "ALL"
        ? activeStore?.id || selectedStoreScope
        : undefined;

  const overviewQuery = useQuery({
    queryKey: ["provio-finance-overview", me.user_id, selectedStoreScope, bounds.from, bounds.to],
    queryFn: () =>
      api<FinanceOverview>("/finance/overview", {
        query: {
          from: bounds.from,
          to: bounds.to,
          store_id: storeParam,
        },
      }),
    enabled: selectedStoreScope !== "NONE",
    refetchInterval: profitDialogOpen ? 15_000 : false,
  });

  const profitTransactionsQuery = useQuery({
    queryKey: ["provio-finance-profit-transactions", me.user_id, selectedStoreScope, bounds.from, bounds.to],
    queryFn: () =>
      api<ProfitSettlementPage>("/finance/settlements", {
        query: {
          from: bounds.from,
          to: bounds.to,
          status: "ALL",
          include_profit: true,
          limit: 100,
          store_id: storeParam,
        },
      }),
    enabled: profitDialogOpen && selectedStoreScope !== "NONE",
    refetchInterval: profitDialogOpen ? 15_000 : false,
  });

  const ov = overviewQuery.data;
  const storeScopeLabel =
    selectedStoreScope === "NONE"
      ? t("Belum Ada Akses Store", "No Store Access Yet")
      : activeStore
        ? `${activeStore.storeCode} · ${activeStore.storeName}`
        : !canViewAllStores
          ? t("Semua Store Diizinkan ({n} Store)", "All Permitted Stores ({n} Stores)", { n: visibleStores.length })
          : t("Semua Store Seller ({n} Store)", "All Seller Stores ({n} Stores)", { n: visibleStores.length });

  const totalOpex =
    (ov?.configured_cost_rules_amt ?? 0) +
    (ov?.posted_expenses_amt ?? 0) +
    (ov?.asset_depreciation_amt ?? 0) +
    (ov?.asset_maintenance_amt ?? 0) +
    (ov?.loan_interest_penalty_amt ?? 0);
  const missingItems = ov?.missing_hpp_items ?? [];
  const missingSkusCount = ov?.missing_hpp_skus_count ?? 0;
  const visibleProfitTransactions = useMemo(() => {
    const q = profitTransactionSearch.trim().toLowerCase();
    const items = profitTransactionsQuery.data?.items ?? [];
    if (!q) return items;
    return items.filter((row) =>
      [row.external_order_sn, row.store_name, row.channel, row.shop_name, ...(row.product_names ?? [])]
        .some((part) => part.toLowerCase().includes(q)),
    );
  }, [profitTransactionsQuery.data?.items, profitTransactionSearch]);
  const profitChartData = useMemo(() => {
    const points = ov?.daily_trend ?? [];
    if (profitChartPeriod === "Hari") return points;
    const grouped = new Map<string, DailyFinancePoint>();
    for (const point of points) {
      const date = new Date(`${point.date}T00:00:00`);
      const groupDate = new Date(date);
      if (profitChartPeriod === "Minggu") {
        groupDate.setDate(date.getDate() - ((date.getDay() + 6) % 7));
      } else {
        groupDate.setDate(1);
      }
      const key = profitChartPeriod === "Minggu"
        ? `${groupDate.getFullYear()}-${String(groupDate.getMonth() + 1).padStart(2, "0")}-${String(groupDate.getDate()).padStart(2, "0")}`
        : `${groupDate.getFullYear()}-${String(groupDate.getMonth() + 1).padStart(2, "0")}`;
      const current = grouped.get(key);
      if (current) {
        current.net_profit += point.net_profit;
        current.net_sales += point.net_sales;
        current.orders += point.orders;
      } else {
        grouped.set(key, { ...point, date: key });
      }
    }
    return Array.from(grouped.values());
  }, [ov?.daily_trend, profitChartPeriod]);

  useEffect(() => {
    if (!missingDrawerOpen) return;
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape") setMissingDrawerOpen(false);
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [missingDrawerOpen]);

  useEffect(() => {
    if (!profitDialogOpen) return;
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape") setProfitDialogOpen(false);
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [profitDialogOpen]);

  useEffect(() => {
    if (!profitDialogOpen) setProfitHover(null);
  }, [profitDialogOpen]);

  function showProfitHover(row: ProfitSettlement, target: HTMLElement) {
    if (profitHoverTimeout.current !== null) window.clearTimeout(profitHoverTimeout.current);
    const rect = target.getBoundingClientRect();
    const width = 320;
    // Grows with the fee lines; the pop-up itself never exceeds the window and scrolls.
    const height = Math.min(window.innerHeight - 24, 396 + orderFees(row, t).length * 21 + (feesToCome(row, t).length > 0 ? 38 : 0));
    const left = Math.max(12, Math.min(rect.right - width, window.innerWidth - width - 12));
    const top = rect.top > height + 20
      ? rect.top - height - 12
      : Math.min(rect.bottom + 12, Math.max(12, window.innerHeight - height - 12));
    setProfitHover({ row, left, top });
  }

  function scheduleHideProfitHover() {
    if (profitHoverTimeout.current !== null) window.clearTimeout(profitHoverTimeout.current);
    profitHoverTimeout.current = window.setTimeout(() => setProfitHover(null), 180);
  }

  // Another store or period is not a change in profit: show its figure at once, without
  // counting up from the previous one, and drop what was typed or shown for that one.
  useEffect(() => {
    lastProfitValue.current = null;
    setProfitDelta(null);
    setProfitHover(null);
  }, [selectedStoreScope, bounds.from, bounds.to]);
  useEffect(() => {
    setHppDrafts({});
    setHppFeedback(null);
  }, [selectedStoreScope]);

  useEffect(() => {
    const target = ov?.net_operating_profit;
    if (target == null || !Number.isFinite(target)) return;

    const previous = lastProfitValue.current;
    lastProfitValue.current = target;
    if (previous == null || !profitDialogOpen) {
      animatedProfitValue.current = target;
      setAnimatedProfit(target);
      return;
    }
    if (target === previous) return;

    const delta = target - previous;
    setProfitDelta(delta);
    setProfitDeltaTitle(soundOnRef.current ? playProfitSound(delta > 0, delta).title : profitMessage(delta).title);
    const clearDelta = window.setTimeout(() => setProfitDelta(null), 5_000);
    const startedAt = performance.now();
    const start = animatedProfitValue.current;
    const duration = 1_100;
    let frame = 0;
    const animate = (now: number) => {
      const progress = Math.min(1, (now - startedAt) / duration);
      const eased = 1 - (1 - progress) ** 4;
      const next = start + (target - start) * eased;
      animatedProfitValue.current = next;
      setAnimatedProfit(next);
      if (progress < 1) frame = window.requestAnimationFrame(animate);
      else animatedProfitValue.current = target;
    };
    frame = window.requestAnimationFrame(animate);
    return () => {
      window.cancelAnimationFrame(frame);
      window.clearTimeout(clearDelta);
    };
  }, [ov?.net_operating_profit, profitDialogOpen]);

  const parseDraftCost = (raw: string | undefined): number => {
    if (!raw) return 0;
    const cleaned = raw.replace(/[^\d]/g, "");
    if (!cleaned) return 0;
    const n = Number(cleaned);
    return Number.isFinite(n) && n > 0 ? n : 0;
  };

  const rowKeyOf = (it: MissingHPPItem) =>
    it.variant_id ? `v:${it.variant_id}` : `u:${it.sku}:${it.product_name}:${it.variation_name}`;

  const dirtyUpdates = useMemo(() => {
    const list: Array<{ key: string; item: MissingHPPItem; cost: number }> = [];
    for (const it of missingItems) {
      if (!it.can_edit || !it.variant_id) continue;
      const key = rowKeyOf(it);
      const cost = parseDraftCost(hppDrafts[key]);
      if (cost > 0) {
        list.push({ key, item: it, cost });
      }
    }
    return list;
  }, [missingItems, hppDrafts]);

  const draftCogsImpact = useMemo(
    () => dirtyUpdates.reduce((acc, row) => acc + row.cost * row.item.units_sold, 0),
    [dirtyUpdates],
  );

  const editableCount = useMemo(() => missingItems.filter((i) => i.can_edit).length, [missingItems]);
  const unmappedCount = useMemo(() => missingItems.filter((i) => !i.can_edit).length, [missingItems]);

  const filteredMissingItems = useMemo(() => {
    const q = missingSearch.trim().toLowerCase();
    return missingItems.filter((it) => {
      if (missingFilter === "MAPPED" && !it.can_edit) return false;
      if (missingFilter === "UNMAPPED" && it.can_edit) return false;
      if (!q) return true;
      return (
        it.sku.toLowerCase().includes(q) ||
        it.external_sku.toLowerCase().includes(q) ||
        it.product_name.toLowerCase().includes(q) ||
        it.variation_name.toLowerCase().includes(q)
      );
    });
  }, [missingItems, missingFilter, missingSearch]);

  const updateHppMutation = useMutation({
    mutationFn: async (payload: {
      items: Array<{ variant_id: string; sku: string; cost: number }>;
      keysToClear: string[];
    }) => {
      return api<{ updated: number; unchanged: number; not_found: string[] }>("/finance/missing-hpp", {
        method: "PUT",
        body: {
          items: payload.items,
          note: t("Diperbarui dari PROViO Finance (Rekonsiliasi SKU Tanpa Harga Modal)", "Updated from PROViO Finance (SKUs Without Cost Price reconciliation)"),
        },
      });
    },
    onSuccess: async (res, vars) => {
      setSavingRowKey(null);
      setHppDrafts((prev) => {
        const next = { ...prev };
        for (const k of vars.keysToClear) {
          delete next[k];
        }
        return next;
      });
      setHppFeedback({
        tone: "ok",
        text: t("Berhasil menyimpan HPP untuk {n} SKU ({u} diperbarui). Laporan Laba Rugi telah disegarkan.", "COGS saved for {n} SKUs ({u} updated). The profit & loss report has been refreshed.", {
          n: formatNumber(vars.items.length),
          u: formatNumber(res.updated),
        }),
      });
      await queryClient.invalidateQueries({ queryKey: ["provio-finance-overview"] });
    },
    onError: (err) => {
      setSavingRowKey(null);
      setHppFeedback({
        tone: "err",
        text: `${t("Gagal menyimpan HPP", "Could not save COGS")}: ${errorMessage(err)}`,
      });
    },
  });

  const handleSaveSingleRow = (it: MissingHPPItem) => {
    if (!it.can_edit || !it.variant_id) return;
    const key = rowKeyOf(it);
    const cost = parseDraftCost(hppDrafts[key]);
    if (cost <= 0) return;
    setHppFeedback(null);
    setSavingRowKey(key);
    updateHppMutation.mutate({
      items: [{ variant_id: it.variant_id, sku: it.sku, cost }],
      keysToClear: [key],
    });
  };

  const handleSaveAllDirty = () => {
    if (dirtyUpdates.length === 0) return;
    setHppFeedback(null);
    setSavingRowKey("__ALL__");
    updateHppMutation.mutate({
      items: dirtyUpdates.map((d) => ({
        variant_id: d.item.variant_id,
        sku: d.item.sku,
        cost: d.cost,
      })),
      keysToClear: dirtyUpdates.map((d) => d.key),
    });
  };

  const plLines = useMemo(() => {
    if (!ov) return [];
    const base = Math.max(1, ov.net_sales);
    return [
      { key: "gross", label: t("Penjualan Kotor (Gross Sales)", "Gross Sales"), amount: ov.gross_sales, pct: (ov.gross_sales / base) * 100, tone: "neutral" },
      { key: "disc", label: t("Diskon Seller", "Seller Discounts"), amount: -ov.seller_discounts, pct: (ov.seller_discounts / base) * 100, tone: "deduct" },
      { key: "refund", label: "Refund", amount: -ov.refund_total, pct: (ov.refund_total / base) * 100, tone: "deduct" },
      ...((ov.returning_total ?? 0) > 0
        ? [
            {
              key: "returning",
              label: t("Retur dalam proses ({n} pesanan, refund belum dicatat Shopee)", "Returns in progress ({n} orders, refund not yet recorded by Shopee)", { n: formatNumber(ov.returning_orders ?? 0) }),
              amount: -(ov.returning_total ?? 0),
              pct: ((ov.returning_total ?? 0) / base) * 100,
              tone: "deduct",
            },
          ]
        : []),
      { key: "net", label: t("Penjualan Bersih (Net Sales)", "Net Sales"), amount: ov.net_sales, pct: 100, tone: "subtotal" },
      { key: "cogs", label: t("Harga Pokok Penjualan (HPP / COGS)", "Cost of Goods Sold (COGS)"), amount: -ov.cogs, pct: (ov.cogs / base) * 100, tone: "deduct" },
      { key: "mp_fee", label: t("Potongan Biaya Marketplace", "Marketplace Fee Deductions"), amount: -ov.total_marketplace_fees, pct: (ov.total_marketplace_fees / base) * 100, tone: "deduct" },
      { key: "gp", label: t("Laba Kotor (Gross Profit)", "Gross Profit"), amount: ov.gross_profit, pct: (ov.gross_profit / base) * 100, tone: "subtotal" },
      { key: "ads", label: `${t("Biaya Iklan Marketplace", "Marketplace Ad Costs")}${ov.ad_tax > 0 ? ` (${t("termasuk PPN 11%", "incl. 11% VAT")} ${formatIDR(ov.ad_tax)})` : ""}`, amount: -ov.ad_spend, pct: (ov.ad_spend / base) * 100, tone: "deduct" },
      { key: "rules", label: t("Aturan Biaya Operasional (Cost Management · {n} aturan)", "Operating Cost Rules (Cost Management · {n} rules)", { n: ov.active_cost_rules_count }), amount: -ov.configured_cost_rules_amt, pct: (ov.configured_cost_rules_amt / base) * 100, tone: "deduct" },
      { key: "exp", label: t("Jurnal Pengeluaran Aktual (Expense Ledger · {n} transaksi)", "Actual Expense Journal (Expense Ledger · {n} transactions)", { n: ov.posted_expenses_count }), amount: -ov.posted_expenses_amt, pct: (ov.posted_expenses_amt / base) * 100, tone: "deduct" },
      ...((ov.asset_depreciation_amt ?? 0) > 0
        ? [{ key: "depr", label: t("Beban Penyusutan & Amortisasi (Asset Management)", "Depreciation & Amortisation (Asset Management)"), amount: -(ov.asset_depreciation_amt ?? 0), pct: ((ov.asset_depreciation_amt ?? 0) / base) * 100, tone: "deduct" as const }]
        : []),
      ...((ov.asset_maintenance_amt ?? 0) > 0
        ? [{ key: "maint", label: t("Beban Pemeliharaan Aset (Asset Management)", "Asset Maintenance (Asset Management)"), amount: -(ov.asset_maintenance_amt ?? 0), pct: ((ov.asset_maintenance_amt ?? 0) / base) * 100, tone: "deduct" as const }]
        : []),
      ...((ov.loan_interest_penalty_amt ?? 0) > 0
        ? [{ key: "int", label: t("Beban Bunga & Denda Pinjaman (Liability Management)", "Loan Interest & Penalties (Liability Management)"), amount: -(ov.loan_interest_penalty_amt ?? 0), pct: ((ov.loan_interest_penalty_amt ?? 0) / base) * 100, tone: "deduct" as const }]
        : []),
    ];
  }, [ov, t]);

  const feeBreakdown = useMemo(() => {
    if (!ov) return [];
    const base = Math.max(1, ov.net_sales);
    const fees: { key: string; label: string; value: number; later?: number }[] = [
      { key: "commission", label: t("Biaya Administrasi", "Admin Fee"), value: ov.commission_fees },
      { key: "service", label: t("Biaya Layanan (program)", "Service Fee (programme)"), value: ov.service_fees },
      { key: "transaction", label: t("Biaya Transaksi (pembayaran)", "Transaction Fee (payment)"), value: ov.transaction_fees },
      { key: "shipping", label: t("Ongkir ditanggung seller", "Shipping paid by seller"), value: ov.shipping_net_cost },
      { key: "return_shipping", label: t("Ongkir Retur", "Return Shipping"), value: ov.return_shipping_cost },
      // Always listed: Shopee charges these two days after the sale, so Rp 0 may not last.
      { key: "affiliate", label: t("Komisi Affiliate", "Affiliate Commission"), value: ov.affiliate_fees, later: ov.upcoming?.affiliate },
      { key: "program", label: t("Program Hemat Biaya Kirim", "Shipping Saver Programme"), value: ov.shipping_program_fees, later: ov.upcoming?.shipping_program },
      ...[
        { key: "processing", label: t("Proses Pesanan", "Order Processing"), value: ov.processing_fees },
        { key: "tax", label: t("Pajak", "Tax"), value: ov.tax_withheld },
        { key: "voucher", label: t("Voucher Toko", "Store Voucher"), value: ov.seller_vouchers },
        { key: "other", label: ov.other_charges < 0 ? t("Kompensasi & penyesuaian Shopee", "Shopee compensation & adjustments") : t("Biaya Lainnya", "Other Fees"), value: ov.other_charges },
      ].filter((f) => f.value),
    ];
    return fees.map((f) => ({ ...f, pct: (f.value / base) * 100 }));
  }, [ov, t]);

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        shortOnPhone
        category="PROViO FINANCE · FINANCIAL & COST GOVERNANCE"
        title="Profit & Loss"
        description={t("Pendapatan, biaya dan laba bersih", "Revenue, costs and net profit")}
        actions={
          <div className="flex w-full flex-wrap items-center gap-2 sm:w-auto">
            {/* On a phone the toolbar right above already names the store. */}
            <span className="hidden h-9 items-center gap-1.5 rounded-xl border border-[#A7F3D0] sm:inline-flex bg-[#ECFDF5] px-3 text-[12px] font-semibold text-[#065F46]">
              <Store className="h-3.5 w-3.5" />
              <span>{storeScopeLabel}</span>
            </span>
            <DateRangeSelect
              value={dateRange}
              onChange={changeDateRange}
              months={ov?.available_months ?? []}
              className="w-full sm:w-auto [&>button]:h-10 [&>button]:w-full sm:[&>button]:h-9 sm:[&>button]:w-auto [&>button>span]:flex-1 [&>button>span]:text-left"
            />
          </div>
        }
      />

      {overviewQuery.isError && (
        <div className="rounded-2xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-3 text-[13px] font-medium text-[#B91C1C]">
          {t("Gagal memuat data PROViO Finance", "Could not load PROViO Finance data")}: {errorMessage(overviewQuery.error)}
        </div>
      )}

      {/* 6 Primary Financial KPIs (3x2 Compact Executive Grid — zero truncation) */}
      <section className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {/* 1. Penjualan Bersih */}
        <div className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-3.5 shadow-xs">
          <div>
            <div className="flex items-center justify-between gap-2.5">
              <p className="text-[12px] font-semibold text-[#475569]">{t("Penjualan Bersih", "Net Sales")}</p>
              <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-[#BAE6FD]/70 bg-[#F0F9FF] text-[#0284C7]">
                <TrendingUp className="h-3.5 w-3.5" />
              </span>
            </div>
            <div className="mt-1.5 flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
              <p className="font-mono text-[clamp(17px,1.5vw,20px)] leading-tight font-bold tracking-[-0.02em] text-[#0F172A] tabular-nums">
                {formatIDRCompact(ov?.net_sales ?? 0)}
              </p>
              <span className="font-mono text-[11px] font-medium text-[#94A3B8] tabular-nums">
                {formatIDR(ov?.net_sales ?? 0)}
              </span>
            </div>
          </div>
          <div className="mt-2.5 flex flex-wrap items-center gap-1.5 border-t border-[#F1F5F9] pt-2 text-[11px] text-[#64748B]">
            <span className="font-semibold text-[#334155] tabular-nums">
              {formatNumber(ov?.total_orders ?? 0)} {t("pesanan", "orders")}
            </span>
            <span className="text-[#CBD5E1]">•</span>
            <span className="tabular-nums">{formatNumber(ov?.total_units ?? 0)} {t("unit terjual", "units sold")}</span>
          </div>
        </div>

        {/* 2. Dana Escrow Cair */}
        <div className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-3.5 shadow-xs">
          <div>
            <div className="flex items-center justify-between gap-2.5">
              <p className="text-[12px] font-semibold text-[#475569]">{t("Dana Escrow Cair", "Escrow Released")}</p>
              <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-[#A7F3D0]/80 bg-[#ECFDF5] text-[#059669]">
                <CheckCircle2 className="h-3.5 w-3.5" />
              </span>
            </div>
            <div className="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1">
              <p className="font-mono text-[clamp(17px,1.5vw,20px)] leading-tight font-bold tracking-[-0.02em] text-[#0F172A] tabular-nums">
                {formatIDRCompact(ov?.confirmed_escrow ?? 0)}
              </p>
              <span className="inline-flex items-center rounded-md border border-[#A7F3D0] bg-[#ECFDF5] px-1.5 py-0.5 text-[10px] font-bold tracking-wide text-[#065F46]">
                CONFIRMED
              </span>
            </div>
          </div>
          <div className="mt-2.5 flex flex-wrap items-center justify-between gap-1.5 border-t border-[#F1F5F9] pt-2 text-[11px] text-[#64748B]">
            <span>
              <strong className="font-semibold text-[#334155] tabular-nums">
                {formatNumber(ov?.confirmed_orders_count ?? 0)}
              </strong>{" "}
              {t("pesanan telah cair", "orders paid out")}
            </span>
            <span className="font-mono text-[10.5px] text-[#94A3B8] tabular-nums">
              {formatIDR(ov?.confirmed_escrow ?? 0)}
            </span>
          </div>
        </div>

        {/* 3. Piutang Settlement */}
        <div className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-3.5 shadow-xs">
          <div>
            <div className="flex items-center justify-between gap-2.5">
              <p className="text-[12px] font-semibold text-[#475569]">{t("Piutang Settlement", "Settlement Receivables")}</p>
              <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-[#FDE68A] bg-[#FFFBEB] text-[#D97706]">
                <Wallet className="h-3.5 w-3.5" />
              </span>
            </div>
            <div className="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1">
              <p className="font-mono text-[clamp(17px,1.5vw,20px)] leading-tight font-bold tracking-[-0.02em] text-[#0F172A] tabular-nums">
                {formatIDRCompact(ov?.estimated_pending_escrow ?? 0)}
              </p>
              <span className="inline-flex items-center rounded-md border border-[#FDE68A] bg-[#FFFBEB] px-1.5 py-0.5 text-[10px] font-bold tracking-wide text-[#B45309]">
                {t("PROSES CAIR", "PAYING OUT")}
              </span>
            </div>
          </div>
          <div className="mt-2.5 flex flex-wrap items-center justify-between gap-1.5 border-t border-[#F1F5F9] pt-2 text-[11px] text-[#64748B]">
            <span>
              <strong className="font-semibold text-[#334155] tabular-nums">
                {formatNumber(ov?.pending_settlement_orders ?? 0)}
              </strong>{" "}
              {t("pesanan menunggu cair", "orders awaiting payout")}
            </span>
            <span className="font-mono text-[10.5px] text-[#94A3B8] tabular-nums">
              {formatIDR(ov?.estimated_pending_escrow ?? 0)}
            </span>
          </div>
        </div>

        {/* 4. Potongan Marketplace */}
        <div className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-3.5 shadow-xs">
          <div>
            <div className="flex items-center justify-between gap-2.5">
              <p className="text-[12px] font-semibold text-[#475569]">{t("Potongan Marketplace", "Marketplace Deductions")}</p>
              <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-[#FECDD3] bg-[#FFF1F2] text-[#E11D48]">
                <Receipt className="h-3.5 w-3.5" />
              </span>
            </div>
            <div className="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1">
              <p className="font-mono text-[clamp(17px,1.5vw,20px)] leading-tight font-bold tracking-[-0.02em] text-[#0F172A] tabular-nums">
                {formatIDRCompact(ov?.total_marketplace_fees ?? 0)}
              </p>
              <span className="inline-flex items-center rounded-md border border-[#FECDD3] bg-[#FFF1F2] px-1.5 py-0.5 font-mono text-[10px] font-bold text-[#BE123C] tabular-nums">
                Take-rate {(ov?.platform_take_rate_pct ?? 0).toFixed(2)}%
              </span>
            </div>
          </div>
          <div className="mt-2.5 flex flex-wrap items-center justify-between gap-1.5 border-t border-[#F1F5F9] pt-2 text-[11px] text-[#64748B]">
            <span>{t("Komisi, layanan & transaksi", "Commission, service & transaction")}</span>
            <span className="font-mono text-[10.5px] text-[#94A3B8] tabular-nums">
              {formatIDR(ov?.total_marketplace_fees ?? 0)}
            </span>
          </div>
        </div>

        {/* 5. Biaya Operasional & Iklan */}
        <div className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-3.5 shadow-xs">
          <div>
            <div className="flex items-center justify-between gap-2.5">
              <p className="text-[12px] font-semibold text-[#475569]">{t("Biaya Operasional & Iklan", "Operating Costs & Ads")}</p>
              <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-[#C7D2FE]/80 bg-[#EEF2FF] text-[#4F46E5]">
                <FileSpreadsheet className="h-3.5 w-3.5" />
              </span>
            </div>
            <div className="mt-1.5 flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
              <p className="font-mono text-[clamp(17px,1.5vw,20px)] leading-tight font-bold tracking-[-0.02em] text-[#0F172A] tabular-nums">
                {formatIDRCompact((ov?.ad_spend ?? 0) + totalOpex)}
              </p>
              <span className="font-mono text-[11px] font-medium text-[#94A3B8] tabular-nums">
                {formatIDR((ov?.ad_spend ?? 0) + totalOpex)}
              </span>
            </div>
          </div>
          <div className="mt-2.5 flex flex-wrap items-center gap-1.5 border-t border-[#F1F5F9] pt-2 text-[11px] text-[#64748B]">
            <span className="inline-flex items-center gap-1 rounded-md bg-[#F8FAFC] px-1.5 py-0.5 font-medium text-[#334155]">
              <span>{t("Iklan", "Ads")}</span>
              <strong className="font-mono font-bold text-[#0F172A] tabular-nums">
                {formatIDRCompact(ov?.ad_spend ?? 0)}
              </strong>
            </span>
            <span className="inline-flex items-center gap-1 rounded-md bg-[#F8FAFC] px-1.5 py-0.5 font-medium text-[#334155]">
              <span>Opex</span>
              <strong className="font-mono font-bold text-[#0F172A] tabular-nums">
                {formatIDRCompact(totalOpex)}
              </strong>
            </span>
          </div>
        </div>

        {/* 6. Laba Bersih Operasional */}
        <div
          className={cn(
            "flex flex-col justify-between rounded-2xl border p-3.5 shadow-xs",
            (ov?.net_operating_profit ?? 0) >= 0
              ? "border-[#A7F3D0] bg-gradient-to-br from-white via-white to-[#ECFDF5]/60"
              : "border-[#FECACA] bg-gradient-to-br from-white via-white to-[#FEF2F2]/60",
          )}
        >
          <button
            type="button"
            onClick={() => {
              unlockProfitSound(); // browsers play sound only after a click
              setProfitDialogOpen(true);
            }}
            aria-label={t("Lihat perubahan laba bersih operasional dan transaksi", "See changes in net operating profit and transactions")}
            className="w-full cursor-pointer rounded-lg text-left transition hover:bg-white/60 focus:outline-none focus-visible:ring-2 focus-visible:ring-[#059669]"
          >
            <div className="flex items-center justify-between gap-2.5">
              <p className="text-[12px] font-bold text-[#0F172A]">{t("Laba Bersih Operasional", "Net Operating Profit")}</p>
              <span
                className={cn(
                  "flex h-7 w-7 shrink-0 items-center justify-center rounded-lg text-white shadow-xs",
                  (ov?.net_operating_profit ?? 0) >= 0 ? "bg-[#059669]" : "bg-[#DC2626]",
                )}
              >
                <Landmark className="h-3.5 w-3.5" />
              </span>
            </div>
            <div className="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1">
              <p
                className={cn(
                  "font-mono text-[clamp(17px,1.5vw,20px)] leading-tight font-bold tracking-[-0.02em] tabular-nums",
                  (ov?.net_operating_profit ?? 0) >= 0 ? "text-[#059669]" : "text-[#DC2626]",
                )}
              >
                {formatIDRCompact(ov?.net_operating_profit ?? 0)}
              </p>
              <span
                className={cn(
                  "inline-flex items-center rounded-md border px-1.5 py-0.5 font-mono text-[10px] font-bold tabular-nums",
                  (ov?.net_operating_profit ?? 0) >= 0
                    ? "border-[#A7F3D0] bg-[#ECFDF5] text-[#065F46]"
                    : "border-[#FECACA] bg-[#FEF2F2] text-[#B91C1C]",
                )}
              >
                Net Margin {(ov?.net_margin_pct ?? 0).toFixed(2)}%
              </span>
              <span
                title={`${t("Laba bersih ÷ HPP", "Net profit ÷ COGS")}${missingSkusCount > 0 ? t(". Terlalu tinggi selama ada SKU tanpa HPP", ". Overstated while some SKUs have no COGS") : ""}`}
                className="inline-flex items-center rounded-md border border-[#C7D2FE] bg-[#EEF2FF] px-1.5 py-0.5 font-mono text-[10px] font-bold text-[#3730A3] tabular-nums"
              >
                {t("Return on HPP", "Return on COGS")} {returnOnHPP(ov?.net_operating_profit ?? 0, ov?.cogs ?? 0)}
              </span>
            </div>
          </button>
          <div className="mt-2.5 flex flex-wrap items-center justify-between gap-1.5 border-t border-black/[0.06] pt-2 text-[11px] text-[#475569]">
            <div className="flex flex-wrap items-center gap-1.5">
              <span>{t("Setelah HPP, fee, iklan & opex", "After COGS, fees, ads & opex")}</span>
              {missingSkusCount > 0 && (
                <button
                  type="button"
                  onClick={() => {
                    setHppFeedback(null);
                    setMissingDrawerOpen(true);
                  }}
                  className="inline-flex items-center gap-1 rounded-md border border-[#FDE68A] bg-[#FFFBEB] px-1.5 py-0.5 text-[10px] font-bold text-[#B45309] transition hover:bg-[#FEF3C7]"
                >
                  <AlertTriangle className="h-2.5 w-2.5" />
                  <span>{formatNumber(missingSkusCount)} SKU tanpa HPP</span>
                </button>
              )}
            </div>
            <span className="font-mono text-[10.5px] font-semibold text-[#0F172A] tabular-nums">
              {formatIDR(ov?.net_operating_profit ?? 0)}
            </span>
          </div>
        </div>
      </section>

      {profitDialogOpen && (
        <div
          className="fixed inset-0 z-[80] flex items-center justify-center bg-[#0F172A]/55 p-3 backdrop-blur-[2px] sm:p-6"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) setProfitDialogOpen(false);
          }}
        >
          <section
            role="dialog"
            aria-modal="true"
            aria-labelledby="profit-dialog-title"
            className="flex max-h-[96vh] w-full max-w-[1600px] flex-col overflow-hidden rounded-2xl border border-[#E2E8F0] bg-[#FCFCFF] shadow-2xl"
          >
            <header className="flex flex-wrap items-center justify-between gap-3 border-b border-[#E8E6FA] bg-white px-4 py-3 sm:px-6">
              <div className="flex min-w-0 items-center gap-3">
                <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl bg-gradient-to-br from-[#8B5CF6] to-[#4F46E5] text-white shadow-md shadow-violet-500/25"><BarChart3 className="h-6 w-6" /></span>
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <h2 id="profit-dialog-title" className="text-lg font-extrabold tracking-tight text-[#111827] sm:text-xl">{t("Laba Bersih Operasional", "Net Operating Profit")}</h2>
                    <span className="inline-flex items-center gap-1.5 rounded-full bg-[#E8F8EF] px-2.5 py-1 text-[11px] font-semibold text-[#16803C]">
                      <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-[#10B981]" /> {t("Diperbarui otomatis · 15 detik", "Auto-refreshes · 15 seconds")}
                    </span>
                  </div>
                  <p className="mt-0.5 truncate text-xs text-[#52617A]">{t("Periode", "Period")}: {bounds.from || t("Semua", "All")} – {bounds.to || t("Sekarang", "Now")} · {storeScopeLabel}</p>
                </div>
              </div>
              <div className="flex flex-wrap items-center justify-end gap-2">
                <button
                  type="button"
                  onClick={() => {
                    const next = !soundOn;
                    setSoundOn(next);
                    setProfitSoundEnabled(next);
                    if (next) {
                      unlockProfitSound();
                      playProfitSound(true, 125_000); // a sample with the chosen voice, style, chime and message
                    }
                  }}
                  aria-pressed={soundOn}
                  title={soundOn ? t("Suara perubahan laba aktif", "Profit change sound on") : t("Suara perubahan laba mati", "Profit change sound off")}
                  className={cn(
                    "inline-flex h-10 items-center gap-1.5 rounded-xl border px-3 text-sm font-semibold shadow-sm transition",
                    soundOn ? "border-[#C4B5FD] bg-[#F5F3FF] text-[#6D28D9]" : "border-[#E6E2FF] bg-white text-[#64748B]",
                  )}
                >
                  {soundOn ? <Volume2 className="h-4 w-4" /> : <VolumeX className="h-4 w-4" />}
                  <span className="hidden sm:inline">{soundOn ? t("Suara aktif", "Sound on") : t("Suara mati", "Sound off")}</span>
                </button>
                <div className="rounded-xl border border-[#E6E2FF] bg-white shadow-sm"><DateRangeSelect value={dateRange} onChange={changeDateRange} months={ov?.available_months ?? []} /></div>
                <label className="flex h-10 items-center gap-2 rounded-xl border border-[#E6E2FF] bg-white px-3 shadow-sm">
                  <Store className="h-4 w-4 shrink-0 text-[#6D28D9]" />
                  <select aria-label={t("Pilih store", "Choose store")} value={selectedStoreScope} onChange={(e) => setSelectedStoreScope(e.target.value)} className="max-w-52 cursor-pointer truncate bg-transparent text-sm font-semibold text-[#18233B] outline-none">
                    {(canViewAllStores || visibleStores.length > 1) && <option value="ALL">{canViewAllStores ? t("Semua Store", "All Stores") : t("Semua Store Diizinkan", "All Permitted Stores")} ({visibleStores.length})</option>}
                    {visibleStores.map((store) => <option key={store.id} value={store.storeCode}>{store.storeName || store.storeCode}</option>)}
                  </select>
                </label>
                <button type="button" onClick={() => setProfitDialogOpen(false)} aria-label={t("Tutup popup", "Close popup")} className="rounded-xl p-2 text-[#68738A] transition hover:bg-[#F3F2FC] hover:text-[#35247A]">
                  <X className="h-5 w-5" />
                </button>
              </div>
            </header>

            <div className="overflow-y-auto p-3 sm:p-5">
              <div className="grid gap-4 lg:grid-cols-[0.95fr_1.3fr]">
                <div className="relative isolate flex min-h-[300px] flex-col justify-between overflow-hidden rounded-[22px] bg-gradient-to-br from-[#0751C9] via-[#1743D0] to-[#8B35EC] p-5 text-white shadow-lg shadow-indigo-900/20 sm:p-7">
                  <div className="pointer-events-none absolute -right-10 -top-14 -z-10 h-56 w-56 rounded-full bg-fuchsia-400/45 blur-3xl" />
                  <div className="pointer-events-none absolute -bottom-16 left-1/3 -z-10 h-44 w-44 rounded-full bg-cyan-300/25 blur-3xl" />
                  <div className="flex items-center justify-between gap-3">
                    <div className="flex items-center gap-2 text-sm font-bold text-white"><Sparkles className="h-4 w-4 text-cyan-200" /> {t("Laba bersih sekarang", "Net profit now")}</div>
                    <span className="inline-flex items-center gap-1.5 rounded-full border border-cyan-200/30 bg-cyan-300/20 px-3 py-1.5 text-[10px] font-extrabold tracking-wide text-cyan-50 shadow-sm shadow-cyan-950/10">
                      <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-[#67F3DC]" /> LIVE
                    </span>
                  </div>
                  <div className="mt-3">
                  <p key={`${ov?.net_operating_profit}-${profitDelta ?? "idle"}`} className="animate-pulse whitespace-nowrap font-mono text-3xl font-extrabold tabular-nums tracking-tight drop-shadow-sm sm:text-5xl lg:text-4xl xl:text-5xl 2xl:text-6xl" style={{ animationDuration: "1.2s", animationIterationCount: profitDelta === null ? 1 : 2 }}>
                    {ov ? formatIDR(animatedProfit) : <span className="inline-flex items-center gap-3 text-2xl font-bold sm:text-3xl"><Loader2 className="h-7 w-7 animate-spin" /> {t("Memuat…", "Loading…")}</span>}
                  </p>
                  <div className="mt-4 flex flex-wrap items-center gap-2">
                    <span className="rounded-full border border-cyan-200/20 bg-cyan-400/20 px-3.5 py-2 text-sm font-semibold text-cyan-50">Net margin <strong className="ml-1 text-base font-extrabold text-white sm:text-lg">{(ov?.net_margin_pct ?? 0).toFixed(2)}%</strong></span>
                    {profitDelta !== null ? (
                      <span className={cn("inline-flex items-center gap-1 rounded-full px-2.5 py-1 font-mono text-xs font-bold tabular-nums shadow-sm", profitDelta >= 0 ? "bg-emerald-300/20 text-emerald-50" : "bg-rose-950/30 text-rose-100")}>
                        {profitDelta >= 0 ? <ArrowUpRight className="h-3.5 w-3.5" /> : <ArrowDownRight className="h-3.5 w-3.5" />}
                        {profitDelta > 0 ? "+" : "−"}{formatIDR(Math.abs(profitDelta))}
                        <span className="ml-1 font-sans font-extrabold">{profitDeltaTitle}</span>
                      </span>
                    ) : (
                      <span className="inline-flex items-center gap-2 text-sm font-semibold text-cyan-50/95"><Activity className="h-4 w-4" />{overviewQuery.isFetching ? "Memperbarui…" : t("Pantauan realtime", "Live monitoring")}</span>
                    )}
                  </div>
                  </div>
                  <div className="mt-4 grid grid-cols-2 gap-y-3 border-t border-white/20 pt-4 sm:grid-cols-4 sm:divide-x sm:divide-white/20">
                    <div className="px-3 sm:pl-0"><div className="flex items-center gap-2 text-xl font-extrabold tabular-nums"><ShoppingCart className="h-5 w-5 text-cyan-100" />{formatNumber(ov?.total_orders ?? 0)}</div><p className="mt-1 text-xs text-blue-50">{t("Transaksi", "Transactions")}</p></div>
                    <div className="px-3"><div className="text-sm font-extrabold tabular-nums sm:text-base">{formatIDRCompact(ov?.net_sales ?? 0)}</div><p className="mt-1 text-xs text-blue-50">{t("Penjualan bersih", "Net sales")}</p></div>
                    <div className="px-3"><div className="text-sm font-extrabold tabular-nums sm:text-base">{formatIDRCompact(ov?.cogs ?? 0)}</div><p className="mt-1 text-xs text-blue-50">{t("HPP (Modal)", "COGS (Cost)")}</p></div>
                    <div className="px-3" title={t("Laba bersih ÷ HPP", "Net profit ÷ COGS")}><div className="text-sm font-extrabold tabular-nums sm:text-base">{returnOnHPP(ov?.net_operating_profit ?? 0, ov?.cogs ?? 0)}</div><p className="mt-1 text-xs text-blue-50">{t("Return on HPP", "Return on COGS")}</p></div>
                  </div>
                </div>
                <div className="rounded-[22px] border border-[#E9E6FA] bg-white p-4 shadow-sm sm:p-5">
                  <div className="mb-2 flex flex-wrap items-center justify-between gap-3">
                    <h3 className="flex items-center gap-2 text-base font-extrabold text-[#172033]"><TrendingUp className="h-5 w-5 text-[#7C3AED]" /> {t("Perubahan laba per", "Profit change per")} {periodLabel(profitChartPeriod).toLowerCase()}</h3>
                    <div className="flex items-center rounded-xl border border-[#EAE7F7] bg-[#FAF9FF] p-1">
                      {(["Hari", "Minggu", "Bulan"] as const).map((period) => <button key={period} type="button" onClick={() => setProfitChartPeriod(period)} className={cn("rounded-lg px-3 py-1.5 text-xs font-bold transition", profitChartPeriod === period ? "bg-gradient-to-r from-[#7C3AED] to-[#5B21B6] text-white shadow-sm" : "text-[#44506A] hover:bg-white")}>{periodLabel(period)}</button>)}
                    </div>
                  </div>
                  <div className="h-[245px] sm:h-[270px]">
                    <ResponsiveContainer width="100%" height="100%">
                      <AreaChart data={profitChartData} margin={{ top: 14, right: 10, left: 10, bottom: 2 }}>
                        <defs><linearGradient id="profitDialogGradient" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stopColor="#9333EA" stopOpacity={0.34} /><stop offset="100%" stopColor="#9333EA" stopOpacity={0.02} /></linearGradient></defs>
                        <CartesianGrid stroke="#E9EAF5" strokeDasharray="4 4" vertical={false} />
                        <XAxis dataKey="date" tick={{ fontSize: 10, fill: "#63708A" }} tickLine={false} axisLine={false} minTickGap={24} />
                        <YAxis tick={{ fontSize: 10, fill: "#63708A" }} tickLine={false} axisLine={false} tickFormatter={(v: number) => formatIDRCompact(v)} width={68} />
                        <Tooltip formatter={(value) => formatIDR(Number(value ?? 0))} labelFormatter={(label) => `${t("Tanggal", "Date")} ${label}`} />
                        <Area type="monotone" dataKey="net_profit" name={t("Laba Bersih Operasional", "Net Operating Profit")} stroke="#7C3AED" strokeWidth={3} fill="url(#profitDialogGradient)" activeDot={{ r: 6, stroke: "white", strokeWidth: 3, fill: "#7C3AED" }} isAnimationActive animationDuration={900} />
                      </AreaChart>
                    </ResponsiveContainer>
                  </div>
                </div>
              </div>

              <div className="mt-4 overflow-hidden rounded-[22px] border border-[#E8E6F6] bg-white shadow-sm">
                <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[#ECEAF7] px-4 py-3.5 sm:px-5">
                  <div className="flex min-w-0 items-center gap-3"><span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-[#F1EAFE] text-[#6D28D9]"><ShoppingCart className="h-5 w-5" /></span><div><h3 className="text-base font-extrabold text-[#172033]">{t("Transaksi penjualan yang berkontribusi", "Contributing sales transactions")}</h3><p className="mt-0.5 text-xs text-[#5F6C84]">{t("Profit bersih setelah HPP, biaya marketplace, iklan produk yang dipesan, biaya per pesanan, dan bagian biaya tetap menurut penjualan.", "Net profit after COGS, marketplace fees, ads of the ordered products, per-order costs and a share of fixed costs by sales.")}</p>
                  {(profitTransactionsQuery.data?.ads_without_orders ?? 0) > 0 && (
                    <p className="mt-0.5 text-xs text-[#B45309]">
                      {t(
                        "{a} dari {b} biaya iklan terpakai untuk produk yang tidak ada pesanannya di hari yang sama. Biaya ini mengurangi laba periode, tetapi tidak dibebankan ke pesanan.",
                        "{a} of {b} in ad costs went to products with no orders that same day. It lowers the period's profit but is not charged to any order.",
                        { a: formatIDR(profitTransactionsQuery.data!.ads_without_orders), b: formatIDR(profitTransactionsQuery.data!.ad_spend) },
                      )}
                    </p>
                  )}</div></div>
                  <div className="flex flex-wrap items-center gap-2">
                    <label className="flex h-10 w-full items-center gap-2 rounded-xl border border-[#E7E6F1] bg-white px-3 sm:w-72"><Search className="h-4 w-4 shrink-0 text-[#8893A9]" /><input value={profitTransactionSearch} onChange={(e) => setProfitTransactionSearch(e.target.value)} placeholder={t("Cari no. pesanan atau produk…", "Search order no. or product…")} className="min-w-0 flex-1 bg-transparent text-sm outline-none placeholder:text-[#8C97AA]" /></label>
                    <span title={`${formatNumber(profitTransactionsQuery.data?.total ?? 0)} ${t("transaksi", "transactions")}`} className="inline-flex h-10 items-center gap-2 rounded-xl border border-[#EFEDFA] bg-white px-3 text-sm font-extrabold text-[#172033] shadow-sm"><span className="text-xs font-semibold text-[#5F6C84]">{t("Total penghasilan", "Total income")}</span><span className="font-mono tabular-nums">{formatIDR((ov?.net_sales ?? 0) - (ov?.total_marketplace_fees ?? 0))}</span></span>
                  </div>
                </div>
                {profitTransactionsQuery.isLoading ? (
                  <div className="flex h-28 items-center justify-center gap-2 text-sm text-[#64748B]"><Loader2 className="h-4 w-4 animate-spin" /> {t("Memuat transaksi…", "Loading transactions…")}</div>
                ) : visibleProfitTransactions.length === 0 ? (
                  <div className="px-4 py-10 text-center text-sm text-[#64748B]">{profitTransactionSearch ? t("Tidak ada transaksi atau produk yang cocok dengan pencarian.", "No transaction or product matches the search.") : t("Belum ada transaksi pada periode ini.", "No transactions in this period yet.")}</div>
                ) : (
                  <div className="max-h-72 overflow-y-auto">
                    <div className="min-w-[1000px]">
                    <div className="sticky top-0 z-10 grid grid-cols-[1.1fr_1.2fr_1fr_1fr_0.8fr_1.1fr] gap-3 border-b border-[#ECEAF7] bg-[#FAF9FE] px-5 py-2.5 text-[11px] font-bold uppercase tracking-wide text-[#52617A]"><span>{t("No. Pesanan", "Order No.")}</span><span>{t("Produk", "Product")}</span><span>{t("Store · Marketplace", "Store · Marketplace")}</span><span>{t("Waktu · Status", "Time · Status")}</span><span className="text-right">{t("Return on HPP", "Return on COGS")}</span><span className="text-right">{t("Profit Bersih", "Net Profit")}</span></div>
                    {visibleProfitTransactions.map((row) => (
                      <div key={row.order_id} className="grid grid-cols-[1.1fr_1.2fr_1fr_1fr_0.8fr_1.1fr] items-center gap-3 border-b border-[#F0EFF7] px-5 py-3 last:border-0 hover:bg-[#FCFBFF]">
                        <div className="flex min-w-0 items-center gap-2.5"><span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-[#F1EAFE] text-[#6D28D9]"><ShoppingCart className="h-4 w-4" /></span><p className="truncate text-sm font-bold text-[#18233B]">{row.external_order_sn || `${t("Pesanan", "Order")} ${row.order_id.slice(0, 8)}`}</p></div>
                        <div className="min-w-0">{row.product_names?.length ? <><p className="truncate text-sm font-semibold text-[#28354D]">{row.product_names[0]}</p>{row.product_names.length > 1 && <p className="mt-0.5 text-[10px] font-semibold text-[#7B8497]">+{row.product_names.length - 1} {t("produk lainnya", "more products")}</p>}</> : <p className="text-xs italic text-[#929CAF]">{t("Nama produk belum tersedia", "Product name not available yet")}</p>}</div>
                        <div className="min-w-0"><p className="truncate text-sm font-semibold text-[#26344D]">{row.store_name}</p><p className="truncate text-[11px] text-[#78849A]">{row.channel}{row.shop_name && row.shop_name !== row.store_name ? ` · ${row.shop_name}` : ""}</p></div>
                        <div><p className="text-xs text-[#53617A]">{row.order_date}</p><span className="mt-1 inline-flex items-center gap-1 rounded-full bg-[#E8F8EF] px-2 py-0.5 text-[10px] font-bold text-[#16803C]">● {row.verification_status === "CONFIRMED" ? t("Terverifikasi", "Verified") : t("Estimasi", "Estimated")}</span></div>
                        <div className="text-right">
                          <p className={cn("font-mono text-sm font-extrabold tabular-nums", !(row.cogs > 0) ? "text-[#8994A8]" : row.profit_contribution >= 0 ? "text-[#3730A3]" : "text-[#DC2626]")}>{returnOnHPP(row.profit_contribution, row.cogs)}</p>
                          <p className={cn("text-[10px]", row.missing_hpp ? "font-semibold text-[#B45309]" : "text-[#8994A8]")}>{!(row.cogs > 0) ? t("HPP belum diisi", "COGS not filled") : row.missing_hpp ? t("HPP belum lengkap", "COGS incomplete") : `HPP ${formatIDR(row.cogs)}`}</p>
                        </div>
                        <div className="text-right"><button type="button" onMouseEnter={(e) => showProfitHover(row, e.currentTarget)} onMouseLeave={scheduleHideProfitHover} onFocus={(e) => showProfitHover(row, e.currentTarget)} onBlur={scheduleHideProfitHover} onClick={(e) => showProfitHover(row, e.currentTarget)} aria-label={t("Profit bersih {amount}. Tampilkan rincian perhitungan", "Net profit {amount}. Show the calculation", { amount: formatIDR(row.profit_contribution) })} aria-describedby={profitHover?.row.order_id === row.order_id ? "profit-calculation-tooltip" : undefined} className={cn("inline-flex cursor-help items-center justify-end gap-1 rounded-md font-mono text-sm font-extrabold tabular-nums underline decoration-dotted underline-offset-4 transition hover:scale-[1.03] focus:outline-none focus-visible:ring-2 focus-visible:ring-violet-400", row.profit_contribution >= 0 ? "text-[#16803C] decoration-[#86CDA8]" : "text-[#DC2626] decoration-[#FCA5A5]")}>{row.profit_contribution >= 0 ? <ArrowUpRight className="h-3.5 w-3.5" /> : <ArrowDownRight className="h-3.5 w-3.5" />}{formatIDR(row.profit_contribution)}</button><p className="text-[10px] text-[#8994A8]">{t("Hover untuk rincian · Penerimaan", "Hover for details · Income")} {formatIDRCompact(row.expected_net_payout)}</p></div>
                      </div>
                    ))}
                    </div>
                  </div>
                )}
              </div>
            </div>
          </section>
        </div>
      )}

      {profitHover && profitDialogOpen && typeof document !== "undefined" && createPortal(
        <div
          id="profit-calculation-tooltip"
          role="tooltip"
          onMouseEnter={() => {
            if (profitHoverTimeout.current !== null) window.clearTimeout(profitHoverTimeout.current);
          }}
          onMouseLeave={() => setProfitHover(null)}
          style={{ left: profitHover.left, top: profitHover.top, width: 320 }}
          className="fixed z-[120] max-h-[calc(100vh-24px)] overflow-y-auto rounded-2xl border border-violet-100 bg-white shadow-[0_18px_55px_rgba(49,30,100,0.24)] ring-1 ring-black/5"
        >
          <div className="bg-gradient-to-r from-violet-700 via-violet-600 to-indigo-600 px-4 py-3 text-white">
            <div className="flex items-center gap-2.5">
              <span className="flex h-9 w-9 items-center justify-center rounded-xl border border-white/20 bg-white/15"><Calculator className="h-4.5 w-4.5" /></span>
              <div className="min-w-0"><p className="text-sm font-bold">{t("Rincian Profit Bersih", "Net Profit Breakdown")}</p><p className="truncate text-[11px] text-violet-100">{t("Pesanan", "Order")} {profitHover.row.external_order_sn}</p></div>
            </div>
          </div>
          <div className="space-y-2.5 px-4 py-3 text-xs">
            <div className="flex items-center justify-between gap-3"><span className="font-semibold text-slate-600">{t("Penjualan bersih", "Net sales")}</span><span className="font-mono font-bold tabular-nums text-emerald-700">{formatIDR(profitHover.row.net_sales ?? 0)}</span></div>
            <div className="my-1 border-t border-dashed border-slate-200" />
            {[
              ["HPP", profitHover.row.cogs],
              [t("Biaya marketplace", "Marketplace fees"), profitHover.row.marketplace_fees],
              [t("Iklan produk ini", "Ads for this product"), profitHover.row.allocated_ad_spend],
              ...(profitHover.row.per_order_costs > 0 ? [[t("Biaya per pesanan", "Per-order costs"), profitHover.row.per_order_costs]] : []),
              [t("Bagian gaji & biaya tetap", "Share of salaries & fixed costs"), profitHover.row.allocated_operating_costs - (profitHover.row.per_order_costs ?? 0)],
            ].map(([label, amount]) => (
              <div key={String(label)}>
                <div className="flex items-center justify-between gap-3"><span className="flex items-center gap-1.5 text-slate-500"><span className="flex h-4 w-4 items-center justify-center rounded-full bg-rose-50 text-[11px] font-bold text-rose-500">−</span>{label}</span><span className="font-mono font-semibold tabular-nums text-slate-700">{formatIDR(Number(amount ?? 0))}</span></div>
                {label === t("Biaya marketplace", "Marketplace fees") && (
                  <div className="ml-2 mt-1.5 space-y-1 border-l-2 border-slate-200 pl-3 text-[11px] text-slate-500">
                    {orderFees(profitHover.row, t).map((f) => (
                      <div key={f.label} className="flex items-center justify-between gap-3"><span>{f.label}</span><span className="font-mono tabular-nums">{formatIDR(f.value)}</span></div>
                    ))}
                    {feesToCome(profitHover.row, t).length > 0 && (
                      <p className="leading-relaxed text-amber-700">{feesToCome(profitHover.row, t).join(t(" dan ", " and "))} {t("bisa menyusul.", "may still follow.")}</p>
                    )}
                  </div>
                )}
              </div>
            ))}
            <p className="pl-5.5 text-[11px] leading-relaxed text-slate-500">
              {profitHover.row.ad_product_spend > 0
                ? profitHover.row.ad_product_orders > 1
                  ? t("Iklan produknya hari itu {amount} termasuk PPN, dibagi {n} pesanan menurut nilai penjualan.", "That day's ads for its products, {amount} including VAT, split over {n} orders by sales value.", {
                          amount: formatIDR(profitHover.row.ad_product_spend),
                          n: formatNumber(profitHover.row.ad_product_orders),
                        })
                  : t("Seluruh iklan produknya hari itu termasuk PPN, karena hanya ada satu pesanan.", "All of that day's ads for its products, including VAT, since there was only one order.")
                : t("Tidak ada biaya iklan untuk produknya hari itu.", "No ad costs for its products that day.")}
            </p>
          </div>
          <div className="mx-4 mb-2 flex items-center justify-between gap-2 rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2.5 text-xs">
            <p className="font-bold text-slate-700">{t("Total penghasilan", "Total income")}</p>
            <p className="font-mono font-bold tabular-nums text-slate-800">{formatIDR((profitHover.row.net_sales ?? 0) - (profitHover.row.marketplace_fees ?? 0))}</p>
          </div>
          <div className="mx-4 mb-4 flex items-center justify-between gap-2 rounded-xl border border-emerald-100 bg-gradient-to-r from-emerald-50 to-teal-50 px-3.5 py-3">
            <div><p className="text-[10px] font-extrabold uppercase tracking-[0.12em] text-emerald-800">{t("Profit bersih", "Net profit")}</p><p className="mt-0.5 text-[10px] text-emerald-700">{t("Penjualan − seluruh biaya", "Sales − all costs")}</p></div>
            <p className={cn("font-mono text-base font-extrabold tabular-nums", profitHover.row.profit_contribution >= 0 ? "text-emerald-700" : "text-rose-600")}>{formatIDR(profitHover.row.profit_contribution)}</p>
          </div>
          <div className="-mt-2 mb-4 flex items-center justify-between gap-2 px-4 text-xs">
            <span className="text-slate-500">{t("Return on HPP", "Return on COGS")} <span className="text-[10px]">{t("(profit ÷ HPP)", "(profit ÷ COGS)")}</span></span>
            <span className="text-right">
              <span className="font-mono font-bold tabular-nums text-indigo-800">{returnOnHPP(profitHover.row.profit_contribution, profitHover.row.cogs)}</span>
              {profitHover.row.missing_hpp && <span className="block text-[10px] font-semibold text-amber-700">{t("Ada produk tanpa HPP", "Some products have no COGS")}</span>}
            </span>
          </div>
        </div>,
        document.body,
      )}

      {/* Rekonsiliasi HPP Tanpa Harga Modal Callout Banner */}
      {missingSkusCount > 0 && (
        <section className="flex flex-col justify-between gap-3.5 rounded-2xl border border-[#FCD34D] bg-gradient-to-r from-[#FFFBEB] via-[#FFFBEB] to-white p-4 shadow-xs lg:flex-row lg:items-center">
          <div className="flex items-start gap-3">
            <span className="mt-0.5 flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border border-[#FDE68A] bg-[#FEF3C7] text-[#D97706]">
              <AlertTriangle className="h-4 w-4" />
            </span>
            <div className="space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <h2 className="text-[13.5px] font-bold text-[#92400E]">
                  {t("Rekonsiliasi HPP / COGS: {n} SKU Terjual Tanpa Harga Modal (HPP = Rp 0)", "COGS Reconciliation: {n} SKUs Sold Without a Cost Price (COGS = Rp 0)", { n: formatNumber(missingSkusCount) })}
                </h2>
                <span className="rounded-md border border-[#FDE68A] bg-white px-2 py-0.5 font-mono text-[11px] font-bold text-[#B45309] tabular-nums">
                  {t("Omzet terdampak", "Affected revenue")} {formatIDR(ov?.missing_hpp_revenue ?? 0)}
                </span>
              </div>
              <p className="text-[12.5px] leading-relaxed text-[#78350F]">
                {t("Terdapat", "There are")}{" "}
                <strong className="font-semibold text-[#92400E]">
                  {formatNumber(ov?.missing_hpp_units_count ?? 0)} {t("unit terjual", "units sold")}
                </strong>{" "}
                {t("dari", "from")}{" "}
                <strong className="font-semibold text-[#92400E]">
                  {formatNumber(ov?.missing_hpp_orders_count ?? 0)} {t("pesanan", "orders")}
                </strong>{" "}
                {t(
                  "pada periode ini yang belum memiliki Harga Modal, baik di master produk, harga PO terakhir, maupun data HPP Insight. SKU ini dihitung dengan",
                  "in this period without a cost price in the product master, the last PO price or Insight COGS data. These SKUs count with",
                )}{" "}<strong className="font-semibold">{t("HPP Rp 0", "COGS Rp 0")}</strong>{" "}{t(
                  "— perbarui HPP SKU tersebut agar nilai COGS dan Laba Bersih tercatat penuh.",
                  "— update their COGS so that COGS and net profit are complete.",
                )}
              </p>
            </div>
          </div>

          <div className="flex shrink-0 flex-wrap items-center gap-2 pl-12 lg:pl-0">
            <Link
              href="/purchase/cost"
              className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#FDE68A] bg-white px-3 text-[12px] font-semibold text-[#92400E] transition hover:bg-[#FEF3C7]"
            >
              <span>{t("Manajemen HPP", "COGS Management")}</span>
              <ExternalLink className="h-3.5 w-3.5" />
            </Link>
            <button
              type="button"
              onClick={() => {
                setHppFeedback(null);
                setMissingDrawerOpen(true);
              }}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#D97706] px-3.5 text-[12.5px] font-bold text-white shadow-xs transition hover:bg-[#B45309]"
            >
              <PackageSearch className="h-4 w-4" />
              <span>{t("Lihat & Perbarui SKU", "View & Update SKUs")} ({formatNumber(missingSkusCount)})</span>
            </button>
          </div>
        </section>
      )}

      {/* Quick Navigation Strip Across PROViO Finance Modules */}
      <section className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-5">
        {[
          {
            href: "/finance/balance",
            title: t("Saldo Transaksi", "Transaction Balance"),
            desc: t("Cocokkan dana yang masuk ke Saldo Penjual dengan setiap pesanan.", "Match the funds entering the Seller Balance with each order."),
            icon: Scale,
          },
          {
            href: "/finance/settlements",
            title: "Escrow & Settlements",
            desc: t("Rekonsiliasi dana cair Shopee/Loopa vs komisi & potongan per pesanan.", "Reconcile Shopee/Loopa payouts against commissions & deductions per order."),
            icon: Wallet,
          },
          {
            href: "/finance/costs",
            title: "Cost Management",
            desc: t("Kelola aturan biaya tetap bulanan, per pesanan, & % pendapatan (schema finance).", "Manage monthly fixed, per-order & % of revenue cost rules (finance schema)."),
            icon: Calculator,
          },
          {
            href: "/finance/expenses",
            title: "Expense Ledger",
            desc: t("Catat pengeluaran aktual operasional, gaji, sewa, pajak & invoice vendor.", "Record actual operating expenses, salaries, rent, taxes & vendor invoices."),
            icon: FileSpreadsheet,
          },
          {
            href: "/growth/calculator",
            title: "Profit Calculator",
            desc: t("Simulasi harga jual, HPP, komisi marketplace, ROAS & target margin SKU.", "Simulate selling price, COGS, marketplace commission, ROAS & SKU target margin."),
            icon: Coins,
          },
        ].map((card) => {
          const Icon = card.icon;
          return (
            <Link
              key={card.href}
              href={card.href}
              className="group flex items-start justify-between gap-3 rounded-2xl border border-[#E6ECF5] bg-white p-4 transition hover:border-[#059669]/40 hover:shadow-sm"
            >
              <div className="space-y-1">
                <div className="inline-flex items-center gap-2 text-[13.5px] font-bold text-[#0F172A] group-hover:text-[#059669]">
                  <Icon className="h-4 w-4 text-[#059669]" />
                  <span>{card.title}</span>
                </div>
                <p className="text-[12px] leading-relaxed text-[#64748B]">{card.desc}</p>
              </div>
              <ArrowRight className="mt-0.5 h-4 w-4 shrink-0 text-[#94A3B8] transition group-hover:translate-x-0.5 group-hover:text-[#059669]" />
            </Link>
          );
        })}
      </section>

      {/* Daily Trend Chart + P&L Statement */}
      <section className="grid grid-cols-1 gap-4 xl:grid-cols-12">
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 xl:col-span-7">
          <div className="mb-4 flex items-center justify-between">
            <div>
              <h2 className="text-[15px] font-bold text-[#0F172A]">{t("Tren Penjualan Bersih, Escrow Cair & Laba Harian", "Daily Net Sales, Escrow Released & Profit Trend")}</h2>
              <p className="text-[12px] text-[#64748B]">
                {t("Periode {from} s/d {to} ({n} hari)", "Period {from} to {to} ({n} days)", {
                  from: ov?.from ?? (bounds.from || "—"),
                  to: ov?.to ?? (bounds.to || "—"),
                  n: ov?.days ?? 30,
                })}
              </p>
            </div>
          </div>
          <div className="h-[290px] w-full">
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={ov?.daily_trend ?? []}>
                <defs>
                  <linearGradient id="finSales" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="5%" stopColor="#0284C7" stopOpacity={0.22} />
                    <stop offset="95%" stopColor="#0284C7" stopOpacity={0} />
                  </linearGradient>
                  <linearGradient id="finProfit" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="5%" stopColor="#059669" stopOpacity={0.28} />
                    <stop offset="95%" stopColor="#059669" stopOpacity={0} />
                  </linearGradient>
                </defs>
                <CartesianGrid strokeDasharray="3 3" stroke="#EEF2F6" />
                <XAxis dataKey="date" tick={{ fontSize: 11, fill: "#64748B" }} tickFormatter={(v: string) => v.slice(5)} />
                <YAxis tick={{ fontSize: 11, fill: "#64748B" }} tickFormatter={(v: number) => formatIDRCompact(v)} width={76} />
                <Tooltip
                  formatter={(val: unknown, name: unknown) => [
                    formatIDR(Number(val) || 0),
                    name === "net_sales"
                      ? t("Penjualan Bersih", "Net Sales")
                      : name === "settled_escrow"
                        ? t("Escrow Cair", "Escrow Released")
                        : t("Laba Bersih", "Net Profit"),
                  ]}
                />
                <Area type="monotone" dataKey="net_sales" stroke="#0284C7" strokeWidth={2} fill="url(#finSales)" />
                <Area type="monotone" dataKey="net_profit" stroke="#059669" strokeWidth={2.2} fill="url(#finProfit)" />
              </AreaChart>
            </ResponsiveContainer>
          </div>
        </div>

        {/* Income Statement (Laporan Laba Rugi) */}
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 xl:col-span-5">
          <div className="mb-3 flex items-center justify-between">
            <div>
              <h2 className="text-[15px] font-bold text-[#0F172A]">{t("Ringkasan Laba Rugi (P&L)", "Profit & Loss Summary (P&L)")}</h2>
              <p className="text-[12px] text-[#64748B]">{t("Terintegrasi langsung dengan schema finance", "Integrated directly with the finance schema")}</p>
            </div>
          </div>

          <div className="divide-y divide-[#F1F5F9] text-[12.5px]">
            {plLines.map((row) => (
              <div key={row.key}>
                <div
                  className={cn(
                    "flex items-center justify-between gap-2 py-2",
                    row.tone === "subtotal" && "bg-[#F8FAFC] px-2 font-bold text-[#0F172A]",
                  )}
                >
                  <div className="flex flex-wrap items-center gap-1.5 pr-2">
                    <span className={cn(row.tone === "deduct" ? "text-[#475569]" : "text-[#0F172A]")}>
                      {row.label}
                    </span>
                    {row.key === "cogs" && missingSkusCount > 0 && (
                      <button
                        type="button"
                        onClick={() => {
                          setHppFeedback(null);
                          setMissingDrawerOpen(true);
                        }}
                        className="inline-flex items-center gap-1 rounded-full border border-[#FCD34D] bg-[#FFFBEB] px-2 py-0.5 text-[10.5px] font-bold text-[#B45309] transition hover:bg-[#FEF3C7]"
                      >
                        <AlertTriangle className="h-3 w-3" />
                        <span>{formatNumber(missingSkusCount)} SKU Tanpa HPP · Perbarui</span>
                      </button>
                    )}
                  </div>
                  <div className="shrink-0 text-right font-mono">
                    <span className={cn(row.amount < 0 ? "text-[#DC2626]" : "text-[#0F172A]")}>
                      {formatIDR(row.amount || 0) /* -0 → 0 */}
                    </span>
                    <span className="ml-2 text-[11px] text-[#94A3B8]">{row.pct.toFixed(1)}%</span>
                  </div>
                </div>
                {row.key === "mp_fee" && (
                  <ul className="mb-2 ml-1 space-y-1 border-l-2 border-[#E2E8F0] pl-3 text-[12px]">
                    {feeBreakdown.map((f) => {
                      const clickable = f.key === "affiliate" || f.key === "program";
                      return (
                        <li key={f.key} className="flex items-center justify-between gap-2">
                          {clickable ? (
                            <button
                              type="button"
                              onClick={() => setFeeDetailKey(f.key as "affiliate" | "program")}
                              className="group text-left text-[#0369A1] transition hover:text-[#0284C7]"
                            >
                              <span className="inline-flex items-center gap-1 underline decoration-[#BAE6FD] underline-offset-2 group-hover:decoration-[#0284C7]">
                                <span>{f.label}</span>
                                <span className="text-[10.5px] font-semibold">→</span>
                              </span>
                              {!!f.later && <span className="block text-[11px] text-[#B45309]">menyusul sekitar {formatIDR(f.later)}</span>}
                            </button>
                          ) : (
                            <span className="text-[#64748B]">
                              {f.label}
                              {!!f.later && <span className="block text-[11px] text-[#B45309]">menyusul sekitar {formatIDR(f.later)}</span>}
                            </span>
                          )}
                          <span className="shrink-0 font-mono text-[#475569]">
                            {formatIDR(-f.value || 0 /* -0 → 0 */)}
                            <span className="ml-2 text-[11px] text-[#94A3B8]">{f.pct.toFixed(1)}%</span>
                          </span>
                        </li>
                      );
                    })}
                    {!!ov?.ads_topup && (
                      <li className="pt-1 text-[11.5px] leading-relaxed text-[#64748B]">
                        {t("Shopee juga memindahkan {amount} ke saldo iklan (Isi Saldo Otomatis). Ini tidak dihitung di sini karena pemakaiannya sudah masuk Biaya Iklan.", "Shopee also moved {amount} to the ad balance (Auto Top-up). It is not counted here because its use is already in Ad Costs.", { amount: formatIDR(ov.ads_topup) })}
                      </li>
                    )}
                    {!!ov?.unitemised_orders && (
                      <li className="flex items-start gap-1 pt-1 text-[11.5px] leading-relaxed text-[#B45309]">
                        <AlertTriangle className="mt-0.5 h-3 w-3 shrink-0" />
                        {t("Rincian {n} pesanan belum lengkap, jadi potongan sebenarnya bisa lebih besar.", "The breakdown of {n} orders is incomplete, so the actual deductions may be larger.", { n: formatNumber(ov.unitemised_orders) })}
                      </li>
                    )}
                  </ul>
                )}
              </div>
            ))}

            <div
              className={cn(
                "mt-2 flex items-center justify-between gap-3 rounded-xl px-3 py-3 text-[13.5px] font-extrabold",
                (ov?.net_operating_profit ?? 0) >= 0
                  ? "bg-[#ECFDF5] text-[#065F46]"
                  : "bg-[#FEF2F2] text-[#B91C1C]",
              )}
            >
              <span>{t("Laba Bersih Operasional", "Net Operating Profit")}</span>
              <span className="shrink-0 font-mono">
                {formatIDR(ov?.net_operating_profit ?? 0)} ({(ov?.net_margin_pct ?? 0).toFixed(2)}%)
              </span>
            </div>
            {ov?.upcoming && (
              <div className="mt-2 rounded-xl border border-[#E2E8F0] px-3 py-2.5 text-[12.5px]">
                <div className="flex items-center justify-between gap-2 text-[#475569]">
                  <span>{t("Perkiraan potongan menyusul", "Estimated deductions still to come")}</span>
                  <span className="shrink-0 font-mono">{formatIDR(-(ov.upcoming.affiliate + ov.upcoming.shipping_program))}</span>
                </div>
                {[
                  { key: "affiliate" as const, label: t("Komisi Affiliate", "Affiliate Commission"), value: ov.upcoming.affiliate },
                  { key: "program" as const, label: t("Program Hemat Biaya Kirim", "Shipping Saver Programme"), value: ov.upcoming.shipping_program },
                ].map((f) => (
                  <div key={f.label} className="mt-0.5 flex items-center justify-between gap-2 pl-3 text-[12px] text-[#64748B]">
                    <button
                      type="button"
                      onClick={() => setFeeDetailKey(f.key)}
                      className="text-left text-[#0369A1] underline decoration-[#BAE6FD] underline-offset-2 hover:text-[#0284C7]"
                    >
                      {f.label} →
                    </button>
                    <span className="shrink-0 font-mono">{formatIDR(-f.value || 0)}</span>
                  </div>
                ))}
                <div className="mt-1.5 flex items-center justify-between gap-2 font-bold text-[#0F172A]">
                  <span>{t("Perkiraan laba akhir", "Estimated final profit")}</span>
                  <span className="shrink-0 font-mono">
                    {formatIDR(ov.net_operating_profit - ov.upcoming.affiliate - ov.upcoming.shipping_program)}
                  </span>
                </div>
                <p className="mt-1.5 text-[11.5px] leading-relaxed text-[#64748B]">
                  {t(
                    "Shopee baru memotong Komisi Affiliate setelah pesanan selesai, dan Program Hemat Biaya Kirim beberapa hari setelah pesanan masuk. Perkiraan untuk {n} pesanan yang belum selesai, menurut {s} pesanan selesai terakhir.",
                    "Shopee deducts the affiliate commission only after an order completes, and the shipping saver programme a few days after it comes in. Estimated for {n} unfinished orders from the last {s} completed orders.",
                    { n: formatNumber(ov.upcoming.orders), s: formatNumber(ov.upcoming.sample) },
                  )}
                </p>
              </div>
            )}
            {ov?.shopee_sales && <ShopeeSalesBox sales={ov.shopee_sales} refund={ov.refund_total + (ov.returning_total ?? 0)} net={ov.net_sales} />}
          </div>

          {(ov?.category_breakdown?.length ?? 0) > 0 && (
            <div className="mt-4 border-t border-[#F1F5F9] pt-3">
              <p className="mb-2 text-[11.5px] font-bold tracking-wider text-[#64748B] uppercase">
                {t("Distribusi Biaya per Kategori (schema finance)", "Cost Distribution by Category (finance schema)")}
              </p>
              <div className="space-y-1.5">
                {ov!.category_breakdown.map((cat) => (
                  <div key={cat.category_id} className="flex items-center justify-between text-[12px]">
                    <span className="font-medium text-[#334155]">{cat.category_name}</span>
                    <span className="font-mono font-semibold text-[#0F172A]">{formatIDR(cat.total_amount)}</span>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>
      </section>

      {/* Slide-over Drawer: Detail Komisi Affiliate / Program Hemat Biaya Kirim */}
      {feeDetailKey && (
        <FeeDetailDrawer
          feeKey={feeDetailKey}
          from={ov?.from ?? bounds.from}
          to={ov?.to ?? bounds.to}
          storeParam={storeParam}
          storeScopeLabel={storeScopeLabel}
          totalRecorded={feeDetailKey === "affiliate" ? (ov?.affiliate_fees ?? 0) : (ov?.shipping_program_fees ?? 0)}
          upcomingAmount={feeDetailKey === "affiliate" ? (ov?.upcoming?.affiliate ?? 0) : (ov?.upcoming?.shipping_program ?? 0)}
          onClose={() => setFeeDetailKey(null)}
        />
      )}

      {/* Slide-over Drawer: Rekonsiliasi SKU Terjual Tanpa Harga Modal */}
      {missingDrawerOpen && (
        <div
          className="fixed inset-0 z-50 flex justify-end"
          role="dialog"
          aria-modal="true"
          aria-label={t("Rekonsiliasi SKU Terjual Tanpa Harga Modal", "Reconcile SKUs Sold Without a Cost Price")}
        >
          <div className="fixed inset-0 bg-slate-900/35 backdrop-blur-[2px]" onClick={() => setMissingDrawerOpen(false)} />
          <div className="relative z-10 m-0 flex h-full w-full max-w-3xl flex-col overflow-hidden bg-white shadow-2xl sm:m-2 sm:h-[calc(100%-1rem)] sm:rounded-2xl sm:border sm:border-[#E2E8F0]">
            {/* Drawer Header */}
            <div className="flex items-start justify-between gap-4 border-b border-[#E6ECF5] bg-[#F8FAFC] px-5 py-4">
              <div className="min-w-0 space-y-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="inline-flex items-center gap-1 rounded-md border border-[#FDE68A] bg-[#FFFBEB] px-2 py-0.5 text-[11px] font-bold text-[#B45309]">
                    <AlertTriangle className="h-3 w-3" />
                    <span>{t("HPP TANPA HARGA MODAL", "COGS WITHOUT COST PRICE")}</span>
                  </span>
                  <span className="text-[11.5px] font-semibold text-[#64748B]">
                    {storeScopeLabel} · {ov?.from ?? bounds.from} {t("s/d", "to")} {ov?.to ?? bounds.to}
                  </span>
                </div>
                <h2 className="text-[16px] font-bold tracking-[-0.01em] text-[#0F172A]">
                  {t("Daftar SKU Terjual Tanpa Harga Modal (HPP = Rp 0)", "SKUs Sold Without a Cost Price (COGS = Rp 0)")}
                </h2>
                <p className="text-[12px] text-[#64748B]">
                  {t("Rumus P&L Finance tetap menggunakan HPP aktual. Isi harga modal per unit di bawah ini untuk memperbarui master HPP dan riwayat biaya secara langsung.", "The Finance P&L keeps using actual COGS. Fill in the unit cost below to update the COGS master and cost history directly.")}
                </p>
              </div>
              <button
                type="button"
                onClick={() => setMissingDrawerOpen(false)}
                aria-label={t("Tutup panel", "Close panel")}
                className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-[#E2E8F0] bg-white text-[#64748B] transition hover:bg-[#F1F5F9] hover:text-[#0F172A]"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            {/* Summary KPI Strip Inside Drawer */}
            <div className="grid grid-cols-2 gap-2.5 border-b border-[#E6ECF5] bg-white px-5 py-3 sm:grid-cols-4">
              <div className="rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] px-3 py-2">
                <p className="text-[11px] font-medium text-[#64748B]">{t("SKU Tanpa HPP", "SKUs Without COGS")}</p>
                <p className="mt-0.5 font-mono text-[15px] font-extrabold text-[#0F172A] tabular-nums">
                  {formatNumber(missingSkusCount)} SKU
                </p>
              </div>
              <div className="rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] px-3 py-2">
                <p className="text-[11px] font-medium text-[#64748B]">{t("Volume Terjual", "Units Sold")}</p>
                <p className="mt-0.5 font-mono text-[15px] font-extrabold text-[#0F172A] tabular-nums">
                  {formatNumber(ov?.missing_hpp_units_count ?? 0)} unit
                </p>
              </div>
              <div className="rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] px-3 py-2">
                <p className="text-[11px] font-medium text-[#64748B]">{t("Omzet SKU Tanpa HPP", "Revenue of SKUs Without COGS")}</p>
                <p className="mt-0.5 font-mono text-[15px] font-extrabold text-[#B45309] tabular-nums">
                  {formatIDRCompact(ov?.missing_hpp_revenue ?? 0)}
                </p>
              </div>
              <div className="rounded-xl border border-[#A7F3D0] bg-[#ECFDF5]/60 px-3 py-2">
                <p className="text-[11px] font-medium text-[#065F46]">{t("Simulasi Tambahan HPP", "Simulated Extra COGS")}</p>
                <p className="mt-0.5 font-mono text-[15px] font-extrabold text-[#059669] tabular-nums">
                  +{formatIDRCompact(draftCogsImpact)}
                </p>
              </div>
            </div>

            {/* Search & Filter Toolbar */}
            <div className="flex flex-col justify-between gap-2.5 border-b border-[#E6ECF5] bg-white px-5 py-3 sm:flex-row sm:items-center">
              <div className="relative flex-1">
                <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-[#94A3B8]" />
                <input
                  type="search"
                  value={missingSearch}
                  onChange={(e) => setMissingSearch(e.target.value)}
                  placeholder={t("Cari kode SKU, nama produk, atau variasi...", "Search SKU code, product name or variant...")}
                  className="h-9 w-full rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] pr-3 pl-8.5 text-[12.5px] text-[#0F172A] placeholder:text-[#94A3B8] focus:border-[#0284C7] focus:bg-white focus:outline-none"
                />
              </div>
              <div className="flex flex-wrap items-center gap-1.5">
                {(
                  [
                    { key: "ALL", label: `${t("Semua", "All")} (${formatNumber(missingItems.length)})` },
                    { key: "MAPPED", label: `${t("Siap Diisi", "Ready to Fill")} (${formatNumber(editableCount)})` },
                    ...(unmappedCount > 0
                      ? [{ key: "UNMAPPED" as const, label: `${t("Belum Terpetakan", "Unmapped")} (${formatNumber(unmappedCount)})` }]
                      : []),
                  ] as const
                ).map((tab) => (
                  <button
                    key={tab.key}
                    type="button"
                    onClick={() => setMissingFilter(tab.key)}
                    className={cn(
                      "h-8 rounded-lg px-2.5 text-[11.5px] font-semibold transition",
                      missingFilter === tab.key
                        ? "bg-[#0F172A] text-white"
                        : "border border-[#E2E8F0] bg-white text-[#475569] hover:bg-[#F8FAFC]",
                    )}
                  >
                    {tab.label}
                  </button>
                ))}
              </div>
            </div>

            {hppFeedback && (
              <div
                className={cn(
                  "mx-5 mt-3 flex items-center justify-between gap-3 rounded-xl border px-3.5 py-2.5 text-[12px] font-medium",
                  hppFeedback.tone === "ok"
                    ? "border-[#A7F3D0] bg-[#ECFDF5] text-[#065F46]"
                    : "border-[#FECACA] bg-[#FEF2F2] text-[#B91C1C]",
                )}
              >
                <div className="flex items-center gap-2">
                  {hppFeedback.tone === "ok" ? (
                    <Check className="h-4 w-4 shrink-0 text-[#059669]" />
                  ) : (
                    <AlertTriangle className="h-4 w-4 shrink-0 text-[#DC2626]" />
                  )}
                  <span>{hppFeedback.text}</span>
                </div>
                <button
                  type="button"
                  onClick={() => setHppFeedback(null)}
                  className="text-[11px] font-bold underline opacity-75 hover:opacity-100"
                >
                  {t("Tutup", "Close")}
                </button>
              </div>
            )}

            {/* SKU List */}
            <div className="flex-1 space-y-2.5 overflow-y-auto px-5 py-4">
              {filteredMissingItems.length === 0 ? (
                <div className="flex flex-col items-center justify-center gap-2 rounded-2xl border border-dashed border-[#CBD5E1] py-14 text-center">
                  <CheckCircle2 className="h-8 w-8 text-[#059669]" />
                  <p className="text-[14px] font-bold text-[#0F172A]">
                    {missingItems.length === 0
                      ? t("Seluruh SKU Terjual Sudah Memiliki Harga Modal (HPP)", "Every SKU Sold Has a Cost Price (COGS)")
                      : t("Tidak ada SKU yang cocok dengan pencarian", "No SKU matches the search")}
                  </p>
                  <p className="max-w-md text-[12px] text-[#64748B]">
                    {missingItems.length === 0
                      ? t("Tidak ditemukan penjualan dengan HPP = Rp 0 pada Store dan rentang tanggal ini.", "No sales with COGS = Rp 0 for this store and date range.")
                      : t("Coba ubah kata kunci pencarian atau filter status pemetaan di atas.", "Try another search keyword or the mapping status filter above.")}
                  </p>
                </div>
              ) : (
                filteredMissingItems.map((it) => {
                  const key = rowKeyOf(it);
                  const draftVal = hppDrafts[key] ?? "";
                  const parsedCost = parseDraftCost(draftVal);
                  const rowImpact = parsedCost * it.units_sold;
                  const isRowSaving = updateHppMutation.isPending && (savingRowKey === key || savingRowKey === "__ALL__");

                  return (
                    <div
                      key={key}
                      className={cn(
                        "rounded-xl border p-3.5 transition",
                        it.can_edit
                          ? parsedCost > 0
                            ? "border-[#059669]/50 bg-[#ECFDF5]/25"
                            : "border-[#E6ECF5] bg-white hover:border-[#CBD5E1]"
                          : "border-[#FDE68A] bg-[#FFFBEB]/40",
                      )}
                    >
                      <div className="flex flex-col justify-between gap-3 lg:flex-row lg:items-center">
                        {/* Left: SKU & Product Metadata */}
                        <div className="min-w-0 flex-1 space-y-1">
                          <div className="flex flex-wrap items-center gap-1.5">
                            <span className="rounded-md border border-[#E2E8F0] bg-[#F8FAFC] px-2 py-0.5 font-mono text-[11.5px] font-bold text-[#0F172A]">
                              {it.sku}
                            </span>
                            {it.variation_name && (
                              <span className="rounded-md bg-[#EEF2FF] px-2 py-0.5 text-[11px] font-semibold text-[#4338CA]">
                                {it.variation_name}
                              </span>
                            )}
                            {it.can_edit ? (
                              <span className="rounded-md border border-[#BAE6FD] bg-[#F0F9FF] px-1.5 py-0.5 text-[10.5px] font-semibold text-[#0369A1]">
                                Master SKU
                              </span>
                            ) : (
                              <span className="rounded-md border border-[#FCD34D] bg-[#FEF3C7] px-1.5 py-0.5 text-[10.5px] font-bold text-[#B45309]">
                                {t("Belum Terpetakan ke Master SKU", "Not Mapped to a Master SKU")}
                              </span>
                            )}
                          </div>

                          <p className="line-clamp-2 text-[13px] leading-snug font-semibold text-[#0F172A]">
                            {it.product_name}
                          </p>

                          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11.5px] text-[#64748B]">
                            <span>
                              {t("Terjual", "Sold")}{" "}
                              <strong className="font-mono font-bold text-[#0F172A] tabular-nums">
                                {formatNumber(it.units_sold)} unit
                              </strong>{" "}
                              ({formatNumber(it.orders_count)} {t("pesanan", "orders")})
                            </span>
                            <span className="text-[#CBD5E1]">•</span>
                            <span>
                              {t("Harga jual rata-rata", "Average selling price")}{" "}
                              <strong className="font-mono font-semibold text-[#334155] tabular-nums">
                                {formatIDR(it.avg_selling_price)}
                              </strong>
                            </span>
                            <span className="text-[#CBD5E1]">•</span>
                            <span>
                              {t("Omzet", "Revenue")}{" "}
                              <strong className="font-mono font-semibold text-[#0F172A] tabular-nums">
                                {formatIDR(it.revenue_amount)}
                              </strong>
                            </span>
                          </div>

                          {it.last_po_unit_cost > 0 && it.can_edit && (
                            <div className="pt-0.5">
                              <button
                                type="button"
                                onClick={() =>
                                  setHppDrafts((prev) => ({
                                    ...prev,
                                    [key]: String(Math.round(it.last_po_unit_cost)),
                                  }))
                                }
                                className="inline-flex items-center gap-1 rounded-md border border-[#A7F3D0] bg-[#ECFDF5] px-2 py-0.5 text-[11px] font-semibold text-[#065F46] transition hover:bg-[#D1FAE5]"
                              >
                                <span>{t("PO Terakhir", "Last PO")}: {formatIDR(it.last_po_unit_cost)}</span>
                                <span className="font-bold underline">{t("· Pakai", "· Use")}</span>
                              </button>
                            </div>
                          )}
                        </div>

                        {/* Right: Inline HPP Input or Mapping Shortcut */}
                        <div className="shrink-0 lg:w-[250px]">
                          {it.can_edit ? (
                            <div className="space-y-1">
                              <div className="flex items-center gap-1.5">
                                <div className="relative flex-1">
                                  <span className="pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2 font-mono text-[11.5px] font-semibold text-[#64748B]">
                                    Rp
                                  </span>
                                  <input
                                    type="text"
                                    inputMode="numeric"
                                    value={draftVal ? formatNumber(parseDraftCost(draftVal)) : ""}
                                    onChange={(e) => {
                                      const digits = e.target.value.replace(/[^\d]/g, "");
                                      setHppDrafts((prev) => ({ ...prev, [key]: digits }));
                                    }}
                                    onKeyDown={(e) => {
                                      if (e.key === "Enter" && parsedCost > 0 && !isRowSaving) {
                                        e.preventDefault();
                                        handleSaveSingleRow(it);
                                      }
                                    }}
                                    placeholder={t("Isi HPP / unit", "COGS / unit")}
                                    aria-label={`${t("Harga modal untuk", "Cost price for")} ${it.sku}`}
                                    className="h-9 w-full rounded-lg border border-[#CBD5E1] bg-white pr-2.5 pl-8 text-right font-mono text-[12.5px] font-bold text-[#0F172A] tabular-nums placeholder:font-sans placeholder:font-normal placeholder:text-[#94A3B8] focus:border-[#059669] focus:outline-none"
                                  />
                                </div>
                                <button
                                  type="button"
                                  disabled={parsedCost <= 0 || updateHppMutation.isPending}
                                  onClick={() => handleSaveSingleRow(it)}
                                  className="inline-flex h-9 shrink-0 items-center gap-1 rounded-lg bg-[#059669] px-3 text-[12px] font-bold text-white shadow-xs transition hover:bg-[#047857] disabled:cursor-not-allowed disabled:opacity-45"
                                >
                                  {isRowSaving ? (
                                    <Loader2 className="h-3.5 w-3.5 animate-spin" />
                                  ) : (
                                    <Save className="h-3.5 w-3.5" />
                                  )}
                                  <span>{t("Simpan", "Save")}</span>
                                </button>
                              </div>
                              {parsedCost > 0 && (
                                <p className="text-right font-mono text-[10.5px] font-semibold text-[#059669] tabular-nums">
                                  {t("Total HPP periode ini", "Total COGS this period")}: {formatIDR(rowImpact)}
                                </p>
                              )}
                            </div>
                          ) : (
                            <div className="flex flex-col items-start gap-1.5 lg:items-end">
                              <p className="text-[11px] leading-snug text-[#92400E] lg:text-right">
                                {t("Item pesanan belum terhubung ke varian master katalog.", "The order item is not linked to a catalogue variant yet.")}
                              </p>
                              <Link
                                href="/sync/sku-mapping"
                                className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-[#F59E0B]/50 bg-white px-2.5 text-[11.5px] font-bold text-[#92400E] transition hover:bg-[#FEF3C7]"
                              >
                                <span>{t("Petakan Master SKU", "Map Master SKU")}</span>
                                <ExternalLink className="h-3 w-3" />
                              </Link>
                            </div>
                          )}
                        </div>
                      </div>
                    </div>
                  );
                })
              )}
            </div>

            {/* Drawer Footer */}
            <div className="flex flex-col justify-between gap-3 border-t border-[#E6ECF5] bg-[#F8FAFC] px-5 py-3.5 sm:flex-row sm:items-center">
              <div className="flex flex-wrap items-center gap-3 text-[12px] text-[#475569]">
                <Link
                  href="/purchase/cost"
                  className="inline-flex items-center gap-1 font-semibold text-[#0284C7] hover:underline"
                >
                  <span>{t("Buka Manajemen HPP Lengkap", "Open Full COGS Management")}</span>
                  <ExternalLink className="h-3.5 w-3.5" />
                </Link>
                <span className="text-[#CBD5E1]">•</span>
                <Link
                  href="/growth/calculator"
                  className="inline-flex items-center gap-1 font-semibold text-[#059669] hover:underline"
                >
                  <span>{t("Simulasi Margin SKU", "SKU Margin Simulation")}</span>
                  <ExternalLink className="h-3.5 w-3.5" />
                </Link>
              </div>

              <div className="flex items-center justify-end gap-2">
                <button
                  type="button"
                  onClick={() => setMissingDrawerOpen(false)}
                  className="h-9 rounded-xl border border-[#CBD5E1] bg-white px-3.5 text-[12.5px] font-semibold text-[#334155] transition hover:bg-[#F1F5F9]"
                >
                  {t("Tutup", "Close")}
                </button>
                <button
                  type="button"
                  disabled={dirtyUpdates.length === 0 || updateHppMutation.isPending}
                  onClick={handleSaveAllDirty}
                  className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#059669] px-4 text-[12.5px] font-bold text-white shadow-xs transition hover:bg-[#047857] disabled:cursor-not-allowed disabled:opacity-45"
                >
                  {updateHppMutation.isPending && savingRowKey === "__ALL__" ? (
                    <Loader2 className="h-4 w-4 animate-spin" />
                  ) : (
                    <Save className="h-4 w-4" />
                  )}
                  <span>
                    {t("Simpan Semua", "Save All")} ({formatNumber(dirtyUpdates.length)} SKU
                    {draftCogsImpact > 0 ? ` · ${formatIDRCompact(draftCogsImpact)}` : ""})
                  </span>
                </button>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

type FeeDetailSettlementRow = {
  order_id: string;
  external_order_sn: string;
  order_date: string;
  store_name: string;
  product_names?: string[];
  order_status: string;
  buyer_paid_amount: number;
  affiliate_fee: number;
  shipping_program_fee: number;
};

function FeeDetailDrawer({
  feeKey,
  from,
  to,
  storeParam,
  storeScopeLabel,
  totalRecorded,
  upcomingAmount,
  onClose,
}: {
  feeKey: "affiliate" | "program";
  from: string;
  to: string;
  storeParam?: string;
  storeScopeLabel: string;
  totalRecorded: number;
  upcomingAmount: number;
  onClose: () => void;
}) {
  const { t } = useLocale();
  const [search, setSearch] = useState("");
  const isAffiliate = feeKey === "affiliate";
  const title = isAffiliate ? t("Detail Komisi Affiliate", "Affiliate Commission Details") : t("Detail Program Hemat Biaya Kirim", "Shipping Saver Programme Details");

  const query = useQuery({
    queryKey: ["provio-finance-fee-detail", feeKey, from, to, storeParam ?? "ALL"],
    queryFn: () =>
      api<{ items: FeeDetailSettlementRow[] }>("/finance/settlements", {
        query: {
          from,
          to,
          fee_type: feeKey,
          limit: 500,
          ...(storeParam ? { store_id: storeParam } : {}),
        },
      }),
    staleTime: 30_000,
  });

  const rows = useMemo(() => {
    const raw = query.data?.items ?? [];
    const q = search.trim().toLowerCase();
    return raw
      .map((r) => ({
        ...r,
        feeValue: isAffiliate ? (r.affiliate_fee ?? 0) : (r.shipping_program_fee ?? 0),
      }))
      .filter((r) => r.feeValue > 0)
      .filter(
        (r) =>
          !q ||
          r.external_order_sn.toLowerCase().includes(q) ||
          (r.store_name ?? "").toLowerCase().includes(q) ||
          (r.product_names ?? []).some((p) => p.toLowerCase().includes(q)),
      )
      .sort((a, b) => b.feeValue - a.feeValue);
  }, [query.data, isAffiliate, search]);

  const rowsTotal = useMemo(() => rows.reduce((acc, r) => acc + r.feeValue, 0), [rows]);

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center p-3 sm:p-5"
      role="dialog"
      aria-modal="true"
      aria-label={title}
    >
      <div className="fixed inset-0 bg-slate-900/45 backdrop-blur-[2px]" onClick={onClose} />
      <div className="relative z-10 flex max-h-[88vh] w-full max-w-3xl flex-col overflow-hidden rounded-2xl border border-[#E2E8F0] bg-white shadow-2xl">
        <div className="flex items-start justify-between gap-4 border-b border-[#E6ECF5] bg-[#F8FAFC] px-5 py-4">
          <div className="min-w-0 space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <span className="inline-flex items-center rounded-md border border-[#BAE6FD] bg-[#F0F9FF] px-2 py-0.5 text-[11px] font-bold text-[#0369A1]">
                {isAffiliate ? t("KOMISI AFFILIATE", "AFFILIATE COMMISSION") : t("PROGRAM HEMAT BIAYA KIRIM", "SHIPPING SAVER PROGRAMME")}
              </span>
              <span className="text-[11.5px] font-semibold text-[#64748B]">
                {storeScopeLabel} · {from} {t("s/d", "to")} {to}
              </span>
            </div>
            <h3 className="text-[16px] font-extrabold text-[#0F172A]">{title}</h3>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label={t("Tutup", "Close")}
            className="rounded-lg p-1.5 text-[#64748B] hover:bg-[#E2E8F0]/70 hover:text-[#0F172A]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="grid grid-cols-3 gap-2.5 border-b border-[#EEF2F6] bg-white px-5 py-3.5">
          <div className="rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] px-3 py-2.5">
            <p className="text-[11px] font-semibold text-[#64748B]">{t("Total Tercatat", "Total Recorded")}</p>
            <p className="mt-0.5 font-mono text-[14px] font-extrabold text-[#DC2626]">
              {formatIDR(-totalRecorded || 0)}
            </p>
          </div>
          <div className="rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] px-3 py-2.5">
            <p className="text-[11px] font-semibold text-[#64748B]">{t("Pesanan Terpotong", "Orders Deducted")}</p>
            <p className="mt-0.5 font-mono text-[14px] font-extrabold text-[#0F172A]">
              {formatNumber(rows.length)}
            </p>
          </div>
          <div className="rounded-xl border border-[#FDE68A] bg-[#FFFBEB] px-3 py-2.5">
            <p className="text-[11px] font-semibold text-[#92400E]">{t("Perkiraan Menyusul", "Estimated to Come")}</p>
            <p className="mt-0.5 font-mono text-[14px] font-extrabold text-[#B45309]">
              {upcomingAmount > 0 ? formatIDR(-upcomingAmount) : "Rp0"}
            </p>
          </div>
        </div>

        <div className="border-b border-[#EEF2F6] px-5 py-3">
          <input
            type="search"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder={t("Cari nomor pesanan atau nama toko…", "Search order number or store name…")}
            className="h-9 w-full rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] px-3 text-[12.5px] text-[#0F172A] focus:border-[#0284C7] focus:bg-white focus:outline-none"
          />
        </div>

        <div className="flex-1 overflow-y-auto px-5 py-3">
          {query.isLoading ? (
            <p className="py-10 text-center text-[12.5px] text-[#64748B]">{t("Memuat rincian pesanan…", "Loading order details…")}</p>
          ) : rows.length === 0 ? (
            <div className="rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-4 text-[12.5px] text-[#475569]">
              <p className="font-semibold text-[#0F172A]">
                {isAffiliate
                  ? t("Belum ada potongan Komisi Affiliate yang tercatat pada periode ini.", "No affiliate commission deductions recorded in this period.")
                  : t("Belum ada potongan Program Hemat Biaya Kirim yang tercatat pada periode ini.", "No shipping saver programme deductions recorded in this period.")}
              </p>
              <p className="mt-1 text-[12px] text-[#64748B]">
                {isAffiliate
                  ? t("Shopee baru mencatat potongan Komisi Affiliate setelah pesanan berstatus selesai (Completed).", "Shopee records the affiliate commission only once an order is Completed.")
                  : t("Shopee baru mencatat potongan Program Hemat Biaya Kirim beberapa hari setelah pesanan masuk.", "Shopee records the shipping saver programme fee a few days after the order comes in.")}
              </p>
            </div>
          ) : (
            <table className="w-full border-collapse text-left text-[12px]">
              <thead>
                <tr className="border-b border-[#EEF2F6] text-[10.5px] font-bold tracking-wider text-[#64748B] uppercase">
                  <th className="py-2 pr-2">{t("Pesanan", "Order")}</th>
                  <th className="py-2 px-2 text-right">{t("Nilai Pesanan", "Order Value")}</th>
                  <th className="py-2 pl-2 text-right">{t("Potongan", "Deduction")}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#F1F5F9]">
                {rows.map((r) => {
                  const pct = r.buyer_paid_amount > 0 ? (r.feeValue / r.buyer_paid_amount) * 100 : 0;
                  return (
                    <tr key={r.order_id} className="hover:bg-[#F8FAFC]">
                      <td className="py-2.5 pr-2">
                        <p className="font-mono font-bold text-[#0F172A]">{r.external_order_sn}</p>
                        <p className="text-[11px] text-[#64748B]">
                          {r.order_date?.slice(0, 16)} · {r.store_name || "—"} · {r.order_status}
                        </p>
                        {r.product_names && r.product_names.length > 0 && (
                          <p className="mt-0.5 max-w-[360px] truncate text-[11px] text-[#475569]" title={r.product_names.join(", ")}>
                            {r.product_names[0]}
                            {r.product_names.length > 1 ? ` (+${r.product_names.length - 1} ${t("produk", "products")})` : ""}
                          </p>
                        )}
                      </td>
                      <td className="py-2.5 px-2 text-right font-mono text-[#334155]">
                        {formatIDR(r.buyer_paid_amount)}
                      </td>
                      <td className="py-2.5 pl-2 text-right font-mono">
                        <span className="font-bold text-[#DC2626]">{formatIDR(-r.feeValue)}</span>
                        <span className="block text-[10.5px] text-[#94A3B8]">{pct.toFixed(1)}%</span>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          )}
        </div>

        <div className="flex items-center justify-between border-t border-[#EEF2F6] bg-[#FAFBFD] px-5 py-3 text-[12px]">
          <span className="text-[#64748B]">
            {t("Menampilkan", "Showing")} <strong>{formatNumber(rows.length)}</strong> {t("pesanan", "orders")} · Total{" "}
            <strong className="font-mono text-[#DC2626]">{formatIDR(-rowsTotal || 0)}</strong>
          </span>
          <button
            type="button"
            onClick={onClose}
            className="h-8 rounded-lg border border-[#CBD5E1] bg-white px-3 font-semibold text-[#334155] hover:bg-[#F8FAFC]"
          >
            {t("Tutup", "Close")}
          </button>
        </div>
      </div>
    </div>
  );
}
