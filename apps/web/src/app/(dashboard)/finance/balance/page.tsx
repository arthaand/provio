"use client";

import { useQuery } from "@tanstack/react-query";
import { AlertTriangle, CheckCircle2, Clock, Info, Loader2, Search, Wallet } from "lucide-react";
import Link from "next/link";
import { useEffect, useMemo, useState, type ReactNode } from "react";
import { dateRangeBounds, DateRangeSelect, type DateRangeValue } from "@/components/enterprise/date-range-filter";
import { EnterpriseDataTable, EnterpriseKpiCard, EnterprisePageHeader, type TableColumn } from "@/components/enterprise/enterprise-ui";
import { api, errorMessage } from "@/lib/api/client";
import { useLocale } from "@/lib/i18n";
import { useSession } from "@/lib/auth/session";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn, formatNumber } from "@/lib/utils/format";
import { useResponsiveDateRange } from "@/features/dashboard/use-responsive-date-range";

type PayoutStatus = "MATCHED" | "DIFFERENT" | "LATE" | "WAITING" | "UNKNOWN";
type Category = "ORDER" | "ADJUSTMENT" | "AFFILIATE" | "ADS" | "PAYMENT" | "OTHER" | "ADVANCE" | "LOAN" | "WITHDRAWAL";

type Balance = {
  from: string;
  to: string;
  available_months: string[];
  shops: {
    channel_account_id: string;
    shop_name: string;
    store_code: string;
    balance: number | null;
    balance_at: string | null;
    pending: number | null;
    synced_from: string | null;
    synced_to: string | null;
    error: string;
  }[];
  net_sales: number;
  marketplace_fees: number;
  ads_topup: number;
  other_sales: number;
  other_orders: number;
  expected: number;
  payouts: Partial<Record<PayoutStatus, { orders: number; expected: number; received: number }>>;
  order_adjustments: number;
  movements: { category: Category; count: number; in: number; out: number }[];
  opening: number | null;
  closing: number | null;
  not_in_pnl: number;
};

type Payout = {
  order_id: string;
  order_sn: string;
  order_date: string;
  store_code: string;
  shop_name: string;
  order_status: string;
  items_sold: number;
  deductions: number;
  expected: number | null;
  received: number;
  adjustments: number;
  difference: number;
  received_at: string | null;
  completed_at: string | null;
  payout_status: PayoutStatus;
};

type Movement = {
  id: string;
  at: string;
  shop_name: string;
  category: Category;
  type: string;
  status: string;
  amount: number;
  effective: boolean;
  balance: number;
  order_sn: string;
  known_order: boolean;
  title: string;
  reason: string;
};

const STATUS_ID: Record<PayoutStatus, { label: string; hint: string; tone: string }> = {
  DIFFERENT: { label: "Selisih", hint: "Dana masuk tidak sama dengan seharusnya", tone: "bg-[#FEF2F2] text-[#B91C1C]" },
  LATE: { label: "Belum masuk", hint: "Pesanan selesai, dana belum ada di saldo", tone: "bg-[#FFFBEB] text-[#B45309]" },
  WAITING: { label: "Menunggu", hint: "Shopee melepas dana setelah pesanan selesai", tone: "bg-[#EFF6FF] text-[#1D4ED8]" },
  MATCHED: { label: "Sesuai", hint: "Dana masuk sama dengan seharusnya", tone: "bg-[#ECFDF5] text-[#065F46]" },
  UNKNOWN: { label: "Di luar riwayat", hint: "Selesai sebelum riwayat saldo yang tersimpan", tone: "bg-[#F1F5F9] text-[#475569]" },
};

const CATEGORY_ID: Record<Category, string> = {
  ORDER: "Dana pesanan",
  ADJUSTMENT: "Penyesuaian",
  AFFILIATE: "Biaya affiliate",
  ADS: "Saldo iklan",
  PAYMENT: "Pembayaran dari saldo",
  OTHER: "Lainnya",
  ADVANCE: "Dana Cepat",
  LOAN: "Pinjaman",
  WITHDRAWAL: "Penarikan",
};

const CATEGORY_HINT_ID: Partial<Record<Category, string>> = {
  PAYMENT: "Misalnya isi saldo iklan",
  ADVANCE: "Dibayar Shopee di muka, dilunasi saat dana pesanan cair",
  LOAN: "Angsuran yang dipotong dari saldo",
};

// Shopee's names of what has no title of its own.
const TYPE_ID: Record<string, string> = {
  ESCROW_VERIFIED_ADD: "Penghasilan pesanan",
  ESCROW_VERIFIED_MINUS: "Penghasilan pesanan minus",
  FAST_ESCROW_DISBURSE: "Pencairan Dana Cepat",
  FAST_ESCROW_DISBURSE_REMAIN: "Sisa Dana Cepat",
  FAST_ESCROW_DEDUCT: "Pelunasan Dana Cepat",
  SPM_DEDUCT: "Pembayaran dari saldo",
  SPM_DEDUCT_DIRECT: "Angsuran pinjaman",
  FULFILMENT_COMPENSATE_ADD: "Kompensasi pesanan hilang",
  RETURN_COMPENSATION_SERVICE_ADD: "Kompensasi jasa kirim",
  SELLER_COMPENSATE_ADD: "Kompensasi",
  AMS_COMMISSION_FEE_DEDUCT: "Komisi affiliate menyusul",
  WITHDRAWAL_CREATED: "Penarikan dana",
  WITHDRAWAL_COMPLETED: "Penarikan selesai",
  WITHDRAWAL_CANCELLED: "Penarikan dibatalkan",
  ADJUSTMENT_ADD: "Penyesuaian masuk",
  ADJUSTMENT_MINUS: "Penyesuaian keluar",
  ADJUSTMENT_CENTER_ADD: "Penyesuaian masuk",
  ADJUSTMENT_CENTER_DEDUCT: "Penyesuaian keluar",
  FSF_COST_PASSING_DEDUCT: "Ongkir pesanan batal",
  PAID_ADS_CHARGE: "Isi saldo iklan",
  PAID_ADS_REFUND: "Pengembalian saldo iklan",
  AFFILIATE_FEE_DEDUCT: "Biaya layanan affiliate",
  AFFILIATE_ADS_SELLER_FEE: "Biaya iklan affiliate",
  AFFILIATE_ADS_SELLER_FEE_REFUND: "Pengembalian iklan affiliate",
};

// English labels of the maps above.
const STATUS_EN: Record<PayoutStatus, { label: string; hint: string }> = {
  DIFFERENT: { label: "Difference", hint: "Funds received differ from what was expected" },
  LATE: { label: "Not received", hint: "Order completed, funds not in the balance yet" },
  WAITING: { label: "Waiting", hint: "Shopee releases funds after the order completes" },
  MATCHED: { label: "Matched", hint: "Funds received equal what was expected" },
  UNKNOWN: { label: "Outside history", hint: "Completed before the stored balance history" },
};

const CATEGORY_EN: Record<Category, string> = {
  ORDER: "Order funds",
  ADJUSTMENT: "Adjustment",
  AFFILIATE: "Affiliate fees",
  ADS: "Ad balance",
  PAYMENT: "Paid from balance",
  OTHER: "Other",
  ADVANCE: "Fast Escrow",
  LOAN: "Loan",
  WITHDRAWAL: "Withdrawal",
};

const CATEGORY_HINT_EN: Partial<Record<Category, string>> = {
  PAYMENT: "For example an ad balance top-up",
  ADVANCE: "Paid by Shopee in advance, settled when the order funds are released",
  LOAN: "Instalments deducted from the balance",
};

const TYPE_EN: Record<string, string> = {
  ESCROW_VERIFIED_ADD: "Order income",
  ESCROW_VERIFIED_MINUS: "Negative order income",
  FAST_ESCROW_DISBURSE: "Fast Escrow payout",
  FAST_ESCROW_DISBURSE_REMAIN: "Fast Escrow remainder",
  FAST_ESCROW_DEDUCT: "Fast Escrow settlement",
  SPM_DEDUCT: "Paid from balance",
  SPM_DEDUCT_DIRECT: "Loan instalment",
  FULFILMENT_COMPENSATE_ADD: "Compensation for lost order",
  RETURN_COMPENSATION_SERVICE_ADD: "Courier compensation",
  SELLER_COMPENSATE_ADD: "Compensation",
  AMS_COMMISSION_FEE_DEDUCT: "Late affiliate commission",
  WITHDRAWAL_CREATED: "Withdrawal",
  WITHDRAWAL_COMPLETED: "Withdrawal completed",
  WITHDRAWAL_CANCELLED: "Withdrawal cancelled",
  ADJUSTMENT_ADD: "Adjustment in",
  ADJUSTMENT_MINUS: "Adjustment out",
  ADJUSTMENT_CENTER_ADD: "Adjustment in",
  ADJUSTMENT_CENTER_DEDUCT: "Adjustment out",
  FSF_COST_PASSING_DEDUCT: "Shipping of cancelled order",
  PAID_ADS_CHARGE: "Ad balance top-up",
  PAID_ADS_REFUND: "Ad balance refund",
  AFFILIATE_FEE_DEDUCT: "Affiliate service fee",
  AFFILIATE_ADS_SELLER_FEE: "Affiliate ad fee",
  AFFILIATE_ADS_SELLER_FEE_REFUND: "Affiliate ad refund",
};

const dateTime = (iso: string | null) =>
  iso ? new Date(iso).toLocaleString("id-ID", { timeZone: "Asia/Jakarta", day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" }) : "–";
const signed = (v: number) => `${v > 0 ? "+" : ""}${formatIDR(v || 0)}`;

function Line({ label, hint, value, strong, sub, onClick }: { label: ReactNode; hint?: string; value: ReactNode; strong?: boolean; sub?: boolean; onClick?: () => void }) {
  return (
    <div className={cn("flex items-start justify-between gap-3 py-2 text-[13px]", strong && "rounded-lg bg-[#F8FAFC] px-2.5 font-bold text-[#0F172A]", sub && "py-1.5 pl-4")}>
      <span className={cn("min-w-0", !strong && "text-[#475569]")}>
        {onClick ? (
          <button type="button" onClick={onClick} className="text-left font-medium text-[#0369A1] hover:underline">
            {label}
          </button>
        ) : (
          label
        )}
        {hint && <span className="block text-[11.5px] font-normal text-[#64748B]">{hint}</span>}
      </span>
      <span className="shrink-0 text-right font-mono tabular-nums">{value}</span>
    </div>
  );
}

export default function FinanceBalancePage() {
  const { t, locale } = useLocale();
  const en = locale === "en";
  // Labels in the current language; the tones stay those of the Indonesian map.
  const STATUS = en
    ? (Object.fromEntries(
        (Object.keys(STATUS_ID) as PayoutStatus[]).map((k) => [k, { ...STATUS_ID[k], ...STATUS_EN[k] }]),
      ) as typeof STATUS_ID)
    : STATUS_ID;
  const CATEGORY = en ? CATEGORY_EN : CATEGORY_ID;
  const CATEGORY_HINT = en ? CATEGORY_HINT_EN : CATEGORY_HINT_ID;
  const TYPE = en ? TYPE_EN : TYPE_ID;
  const me = useSession();
  const { activeStore, selectedStoreScope } = useSellerStores();
  const [dateRange, setDateRange] = useResponsiveDateRange("LAST_30_DAYS");
  const [view, setView] = useState<"orders" | "movements">("orders");
  const [status, setStatus] = useState<PayoutStatus | "CHECK" | "">("CHECK");
  const [category, setCategory] = useState<Category | "">("");
  const [draft, setDraft] = useState("");
  const [search, setSearch] = useState("");
  const bounds = useMemo(() => dateRangeBounds(dateRange), [dateRange]);

  // The same period as Finance Overview, whose figures are checked here.
  const rangeKey = `provio_finance_date_range:${me.user_id}`;
  useEffect(() => {
    try {
      const saved = new URL(window.location.href).searchParams.get("date_range") ?? window.sessionStorage.getItem(rangeKey);
      if (saved) setDateRange(saved);
    } catch {
      // Without browser storage the default stays.
    }
  }, [rangeKey, setDateRange]);
  function changeRange(value: DateRangeValue) {
    setDateRange(value);
    try {
      window.sessionStorage.setItem(rangeKey, value);
    } catch {
      // Applies to this page only.
    }
  }
  useEffect(() => {
    const id = window.setTimeout(() => setSearch(draft.trim()), 350);
    return () => window.clearTimeout(id);
  }, [draft]);

  const enabled = selectedStoreScope !== "NONE";
  const scope = { from: bounds.from, to: bounds.to, store_id: selectedStoreScope === "ALL" ? undefined : activeStore?.id || selectedStoreScope };
  const base = [me.user_id, selectedStoreScope, bounds.from, bounds.to];
  const summary = useQuery({ queryKey: ["provio-finance-balance", ...base], queryFn: () => api<Balance>("/finance/balance", { query: scope }), enabled });
  const orders = useQuery({
    queryKey: ["provio-finance-balance-orders", ...base, status, search],
    queryFn: () => api<{ items: Payout[]; total: number }>("/finance/balance/orders", { query: { ...scope, status, q: search } }),
    enabled: enabled && view === "orders",
  });
  const movements = useQuery({
    queryKey: ["provio-finance-balance-movements", ...base, category, search],
    queryFn: () => api<{ items: Movement[]; total: number }>("/finance/balance/movements", { query: { ...scope, category, q: search } }),
    enabled: enabled && view === "movements",
  });

  const b = summary.data;
  const group = (s: PayoutStatus) => b?.payouts[s] ?? { orders: 0, expected: 0, received: 0 };
  const received = (["MATCHED", "DIFFERENT"] as const).reduce((sum, s) => sum + group(s).received, 0);
  const difference = group("DIFFERENT").received - group("DIFFERENT").expected;
  const toCheck = group("DIFFERENT").orders + group("LATE").orders;
  const shops = b?.shops ?? [];
  const synced = shops.filter((s) => s.synced_to);
  const balance = synced.reduce((sum, s) => sum + (s.balance ?? 0), 0);
  const pending = shops.some((s) => s.pending !== null) ? shops.reduce((sum, s) => sum + (s.pending ?? 0), 0) : null;
  const failing = shops.filter((s) => s.error);
  const moved = (b?.movements ?? []).reduce((sum, m) => sum + m.in + m.out, 0);
  const unexplained = b && b.opening !== null && b.closing !== null ? Math.round(b.closing - b.opening - moved) : 0;

  function show(next: PayoutStatus | "CHECK" | "") {
    setView("orders");
    setStatus(next);
    document.getElementById("balance-detail")?.scrollIntoView({ behavior: "smooth", block: "start" });
  }

  const orderColumns: TableColumn<Payout>[] = [
    {
      key: "order",
      header: t("Pesanan", "Order"),
      sortValue: (r) => r.order_date,
      csvValue: (r) => r.order_sn,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.order_sn}</p>
          <p className="text-[11.5px] text-[#64748B]">
            {r.order_date} · {r.shop_name}
          </p>
        </div>
      ),
    },
    { key: "sold", header: t("Penjualan", "Sales"), align: "right", sortValue: (r) => r.items_sold, csvValue: (r) => r.items_sold, render: (r) => <span className="font-mono tabular-nums">{formatIDR(r.items_sold)}</span> },
    {
      key: "deductions",
      header: t("Potongan", "Deductions"),
      align: "right",
      sortValue: (r) => r.deductions,
      csvValue: (r) => r.deductions,
      render: (r) => <span className="font-mono text-[#64748B] tabular-nums">{formatIDR(-r.deductions || 0)}</span>,
    },
    {
      key: "expected",
      header: t("Seharusnya diterima", "Expected"),
      align: "right",
      sortValue: (r) => r.expected ?? 0,
      csvValue: (r) => r.expected ?? "",
      render: (r) => <span className="font-mono font-semibold tabular-nums">{r.expected === null ? "–" : formatIDR(r.expected)}</span>,
    },
    {
      key: "received",
      header: t("Masuk ke saldo", "Credited to balance"),
      align: "right",
      sortValue: (r) => r.received,
      csvValue: (r) => r.received,
      render: (r) => (
        <div>
          <p className="font-mono font-semibold tabular-nums">{r.received_at ? formatIDR(r.received) : "–"}</p>
          {r.received_at && <p className="text-[11.5px] text-[#64748B]">{dateTime(r.received_at)}</p>}
          {r.adjustments !== 0 && <p className="text-[11.5px] text-[#B45309]">penyesuaian {signed(r.adjustments)}</p>}
        </div>
      ),
    },
    {
      key: "difference",
      header: t("Selisih", "Difference"),
      align: "right",
      sortValue: (r) => r.difference,
      csvValue: (r) => r.difference,
      render: (r) => (
        <span className={cn("font-mono font-bold tabular-nums", Math.abs(r.difference) <= 1 ? "text-[#94A3B8]" : r.difference < 0 ? "text-[#DC2626]" : "text-[#059669]")}>
          {r.payout_status === "WAITING" || r.payout_status === "UNKNOWN" ? "–" : Math.abs(r.difference) <= 1 ? "Rp 0" : signed(r.difference)}
        </span>
      ),
    },
    {
      key: "status",
      header: "Status",
      sortValue: (r) => r.payout_status,
      csvValue: (r) => STATUS[r.payout_status].label,
      render: (r) => (
        <div>
          <span title={STATUS[r.payout_status].hint} className={cn("inline-block rounded-md px-2 py-0.5 text-[11.5px] font-bold", STATUS[r.payout_status].tone)}>
            {STATUS[r.payout_status].label}
          </span>
          <p className="mt-0.5 text-[11.5px] text-[#64748B]">
            {r.order_status === "CANCELLED" ? t("Pesanan dibatalkan", "Order cancelled") : r.completed_at ? `${t("Selesai", "Completed")} ${dateTime(r.completed_at)}` : t("Belum selesai", "Not completed")}
          </p>
        </div>
      ),
    },
  ];

  const movementColumns: TableColumn<Movement>[] = [
    { key: "at", header: "Waktu", sortValue: (r) => r.at, csvValue: (r) => dateTime(r.at), render: (r) => <div><p className="text-[12.5px]">{dateTime(r.at)}</p><p className="text-[11.5px] text-[#64748B]">{r.shop_name}</p></div> },
    {
      key: "what",
      header: t("Keterangan", "Description"),
      csvValue: (r) => [r.title || TYPE[r.type] || r.type, r.reason].filter(Boolean).join(" · "),
      render: (r) => (
        <div className="max-w-[360px]">
          <p className="text-[12.5px] font-semibold text-[#0F172A]">{r.title || TYPE[r.type] || r.type}</p>
          {r.reason && !r.reason.startsWith("SPM ") && <p className="text-[11.5px] text-[#64748B]">{r.reason}</p>}
          {r.order_sn && (
            <p className="font-mono text-[11.5px] text-[#475569]">
              {r.order_sn}
              {!r.known_order && <span className="ml-1 font-sans text-[#B45309]">{t("tidak ada di PROViO", "not in PROViO")}</span>}
            </p>
          )}
        </div>
      ),
    },
    { key: "category", header: t("Jenis", "Type"), sortValue: (r) => r.category, csvValue: (r) => CATEGORY[r.category], render: (r) => <span className="text-[12.5px] text-[#475569]">{CATEGORY[r.category]}</span> },
    {
      key: "amount",
      header: t("Jumlah", "Amount"),
      align: "right",
      sortValue: (r) => r.amount,
      csvValue: (r) => r.amount,
      render: (r) => (
        <div>
          <p className={cn("font-mono font-bold tabular-nums", !r.effective ? "text-[#94A3B8]" : r.amount < 0 ? "text-[#DC2626]" : "text-[#059669]")}>{signed(r.amount)}</p>
          {!r.effective && <p className="text-[11.5px] text-[#64748B]">{r.status === "FAILED" ? t("Gagal", "Failed") : t("Tidak mengubah saldo", "Does not change the balance")}</p>}
        </div>
      ),
    },
    { key: "balance", header: t("Saldo setelahnya", "Balance after"), align: "right", csvValue: (r) => r.balance, render: (r) => <span className="font-mono text-[#475569] tabular-nums">{formatIDR(r.balance)}</span> },
  ];

  const chip = (active: boolean) =>
    cn("rounded-lg px-3 py-1.5 text-[12.5px] font-semibold transition", active ? "bg-[#059669] text-white" : "bg-[#F1F5F9] text-[#475569] hover:bg-[#E2E8F0]");
  const total = view === "orders" ? orders.data?.total : movements.data?.total;

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        shortOnPhone
        category={t("PROVIO FINANCE · SALDO & REKONSILIASI", "PROVIO FINANCE · BALANCE & RECONCILIATION")}
        title={t("Informasi Saldo Transaksi", "Transaction Balance")}
        description={t("Mencocokkan dana yang masuk ke Saldo Penjual Shopee dengan setiap pesanan di Laporan Laba Rugi.", "Matches the funds entering the Shopee Seller Balance with each order in the profit & loss report.")}
        actions={<DateRangeSelect value={dateRange} onChange={changeRange} months={b?.available_months ?? []} />}
      />

      {summary.isError && (
        <p className="rounded-xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-3 text-[13px] text-[#B91C1C]">{t("Gagal memuat saldo", "Could not load the balance")}: {errorMessage(summary.error)}</p>
      )}
      {failing.length > 0 && (
        <p className="flex items-start gap-2 rounded-xl border border-[#FDE68A] bg-[#FFFBEB] px-4 py-3 text-[13px] text-[#92400E]">
          <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
          <span>
            {t("Saldo {shops} gagal diperbarui, jadi datanya bisa tertinggal. Pesan Shopee:", "The balance of {shops} could not be refreshed, so the data may lag. Shopee says:", {
              shops: failing.map((s) => s.shop_name).join(", "),
            })}{" "}
            {failing[0].error}
          </span>
        </p>
      )}

      {!b ? (
        !summary.isError && (
          <div className="flex h-40 items-center justify-center gap-2 text-[13px] text-[#64748B]">
            <Loader2 className="h-4 w-4 animate-spin" /> {t("Mencocokkan pesanan dengan saldo…", "Matching orders with the balance…")}
          </div>
        )
      ) : synced.length === 0 ? (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white px-6 py-10 text-center">
          <Wallet className="mx-auto h-8 w-8 text-[#94A3B8]" />
          <p className="mt-3 text-[15px] font-bold text-[#0F172A]">{shops.length === 0 ? t("Belum ada toko Shopee yang terhubung", "No Shopee store connected yet") : t("Riwayat saldo belum diambil", "Balance history not fetched yet")}</p>
          <p className="mx-auto mt-1 max-w-md text-[13px] leading-relaxed text-[#64748B]">
            {shops.length === 0
              ? t("Halaman ini membaca Saldo Penjual dari toko Shopee pada cakupan Store yang dipilih.", "This page reads the Seller Balance of the Shopee stores in the selected store scope.")
              : t("PROViO mengambilnya dari Shopee bersama jadwal tarik pesanan. Riwayat 120 hari terisi dalam beberapa kali tarikan.", "PROViO fetches it from Shopee with the order pull schedule. 120 days of history fill in over a few pulls.")}
          </p>
        </div>
      ) : (
        <>
          <section
            className={cn(
              "flex flex-wrap items-center justify-between gap-3 rounded-2xl border px-5 py-4",
              toCheck > 0 ? "border-[#FDE68A] bg-[#FFFBEB]" : "border-[#A7F3D0] bg-[#ECFDF5]",
            )}
          >
            <div className="flex items-start gap-3">
              {toCheck > 0 ? <AlertTriangle className="mt-0.5 h-5 w-5 shrink-0 text-[#B45309]" /> : <CheckCircle2 className="mt-0.5 h-5 w-5 shrink-0 text-[#059669]" />}
              <div>
                <p className="text-[15px] font-bold text-[#0F172A]">
                  {toCheck > 0
                    ? t("{n} pesanan perlu dicek", "{n} orders to check", { n: formatNumber(toCheck) })
                    : group("MATCHED").orders > 0
                      ? t("Dana {n} pesanan sudah masuk dan sesuai", "Funds of {n} orders received and matched", { n: formatNumber(group("MATCHED").orders) })
                      : t("Belum ada dana yang dilepas untuk periode ini", "No funds released for this period yet")}
                </p>
                <p className="text-[13px] text-[#475569]">
                  {toCheck > 0
                    ? [
                        group("DIFFERENT").orders && t("{n} pesanan berselisih {d}", "{n} orders differ by {d}", { n: formatNumber(group("DIFFERENT").orders), d: signed(difference) }),
                        group("LATE").orders && t("{n} pesanan selesai belum dibayar ({a})", "{n} completed orders not yet paid ({a})", { n: formatNumber(group("LATE").orders), a: formatIDR(group("LATE").expected) }),
                      ]
                        .filter(Boolean)
                        .join(" · ")
                    : t("{n} pesanan masih menunggu selesai.", "{n} orders are still waiting to complete.", { n: formatNumber(group("WAITING").orders) })}
                </p>
              </div>
            </div>
            {toCheck > 0 && (
              <button type="button" onClick={() => show("CHECK")} className="rounded-xl bg-[#B45309] px-4 py-2 text-[13px] font-semibold text-white hover:bg-[#92400E]">
                {t("Lihat pesanannya", "See the orders")}
              </button>
            )}
          </section>

          <section className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 xl:grid-cols-4">
            <EnterpriseKpiCard
              label={t("Saldo Penjual sekarang", "Seller Balance now")}
              value={formatIDR(balance)}
              subtext={`${t("Per", "As of")} ${dateTime(synced.map((s) => s.synced_to!).sort()[0])}`}
              icon={<Wallet className="h-4 w-4" />}
            />
            <EnterpriseKpiCard
              label={t("Masih ditahan Shopee", "Still held by Shopee")}
              value={pending === null ? "–" : formatIDR(pending)}
              subtext={t("Dari pesanan belum selesai", "From orders not completed yet")}
              icon={<Clock className="h-4 w-4" />}
              tone="amber"
            />
            <EnterpriseKpiCard
              label={t("Sudah diterima periode ini", "Received this period")}
              value={formatIDR(received)}
              subtext={`${formatNumber(group("MATCHED").orders + group("DIFFERENT").orders)} ${t("pesanan", "orders")}`}
              icon={<CheckCircle2 className="h-4 w-4" />}
              tone="emerald"
            />
            <EnterpriseKpiCard
              label={t("Perlu dicek", "To check")}
              value={formatNumber(toCheck)}
              subtext={t("Selisih atau belum masuk", "Different or not received")}
              icon={<AlertTriangle className="h-4 w-4" />}
              tone={toCheck > 0 ? "red" : "default"}
            />
          </section>

          <section className="grid grid-cols-1 gap-4 xl:grid-cols-2">
            <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
              <h2 className="text-[15px] font-bold text-[#0F172A]">{t("Dari Laba Rugi ke dana diterima", "From Profit & Loss to funds received")}</h2>
              <p className="mb-2 text-[12.5px] text-[#64748B]">
                {t("Pesanan yang dibuat {from} s/d {to}, sama seperti", "Orders created {from} to {to}, the same as", { from: b.from, to: b.to })}{" "}
                <Link href={`/finance?date_range=${encodeURIComponent(dateRange)}`} className="font-semibold text-[#0369A1] hover:underline">
                  Profit & Loss
                </Link>
              </p>
              <Line label={t("Penjualan Bersih", "Net Sales")} value={formatIDR(b.net_sales)} />
              <Line label={t("Potongan Biaya Marketplace", "Marketplace Fee Deductions")} value={formatIDR(-b.marketplace_fees || 0)} />
              <Line label={t("Isi Saldo Iklan Otomatis", "Ad Balance Auto Top-up")} hint={t("Dipindahkan Shopee ke saldo iklan", "Moved by Shopee to the ad balance")} value={formatIDR(-b.ads_topup || 0)} />
              {b.other_sales !== 0 && (
                <Line
                  label={t("Di luar Saldo Penjual Shopee", "Outside the Shopee Seller Balance")}
                  hint={b.other_orders > 0 ? t("{n} pesanan kanal lain, atau dananya belum diketahui", "{n} orders from other channels, or with unknown funds", { n: formatNumber(b.other_orders) }) : t("Pesanan yang rincian dananya belum lengkap", "Orders whose fund breakdown is incomplete")}
                  value={formatIDR(-b.other_sales)}
                />
              )}
              <Line strong label={t("Dana yang seharusnya diterima", "Funds that should be received")} value={formatIDR(b.expected)} />
              {(["MATCHED", "DIFFERENT", "WAITING", "LATE", "UNKNOWN"] as const)
                .filter((s) => group(s).orders > 0)
                .map((s) => (
                  <Line
                    key={s}
                    sub
                    onClick={() => show(s)}
                    label={`${STATUS[s].label} · ${formatNumber(group(s).orders)} ${t("pesanan", "orders")}`}
                    hint={STATUS[s].hint}
                    value={
                      s === "DIFFERENT" ? (
                        <>
                          {formatIDR(group(s).received)}
                          <span className="block text-[11.5px] text-[#DC2626]">selisih {signed(difference)}</span>
                        </>
                      ) : (
                        formatIDR(group(s).expected)
                      )
                    }
                  />
                ))}
              <Line strong label={t("Sudah masuk ke saldo", "Already in the balance")} value={formatIDR(received)} />
              {b.order_adjustments !== 0 && (
                <Line label={t("Penyesuaian untuk pesanan ini", "Adjustments for these orders")} hint={t("Kompensasi atau potongan yang dicatat terpisah oleh Shopee", "Compensation or deductions Shopee records separately")} value={signed(b.order_adjustments)} />
              )}
            </div>

            <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
              <h2 className="text-[15px] font-bold text-[#0F172A]">{t("Mutasi Saldo Penjual", "Seller Balance Movements")}</h2>
              <p className="mb-2 text-[12.5px] text-[#64748B]">
                {t("Semua uang masuk dan keluar {from} s/d {to}, termasuk untuk pesanan dari periode sebelumnya", "All money in and out {from} to {to}, including for orders from earlier periods", { from: b.from, to: b.to })}
              </p>
              <Line label={t("Saldo awal", "Opening balance")} value={b.opening === null ? t("Belum ada riwayat", "No history yet") : formatIDR(b.opening)} />
              {b.movements.length === 0 && <p className="py-3 text-[13px] text-[#64748B]">{t("Tidak ada mutasi pada periode ini.", "No movements in this period.")}</p>}
              {b.movements.map((m) => (
                <Line
                  key={m.category}
                  sub
                  onClick={() => {
                    setView("movements");
                    setCategory(m.category);
                    document.getElementById("balance-detail")?.scrollIntoView({ behavior: "smooth", block: "start" });
                  }}
                  label={`${CATEGORY[m.category]} · ${formatNumber(m.count)}`}
                  hint={CATEGORY_HINT[m.category]}
                  value={
                    <>
                      {m.in !== 0 && <span className="block text-[#059669]">{signed(m.in)}</span>}
                      {m.out !== 0 && <span className="block text-[#DC2626]">{signed(m.out)}</span>}
                    </>
                  }
                />
              ))}
              {unexplained !== 0 && <Line label={t("Mutasi yang tidak dilaporkan Shopee", "Movements Shopee did not report")} value={signed(unexplained)} />}
              <Line strong label={t("Saldo akhir", "Closing balance")} value={b.closing === null ? t("Belum ada riwayat", "No history yet") : formatIDR(b.closing)} />
              {b.not_in_pnl !== 0 && (
                <p className="mt-3 flex items-start gap-2 rounded-xl bg-[#EFF6FF] px-3 py-2.5 text-[12.5px] leading-relaxed text-[#1E40AF]">
                  <Info className="mt-0.5 h-4 w-4 shrink-0" />
                  <span>
                    {t("Penyesuaian, biaya affiliate, dan mutasi lainnya sebesar", "Adjustments, affiliate fees and other movements of")} <strong>{signed(b.not_in_pnl)}</strong>{" "}
                    {t("belum dihitung di Laporan Laba Rugi.", "are not counted in the profit & loss report yet.")}
                  </span>
                </p>
              )}
              {shops.length > 1 && (
                <div className="mt-4 border-t border-[#EEF2F6] pt-3">
                  <p className="text-[12.5px] font-bold text-[#0F172A]">{t("Saldo sekarang per toko", "Current balance per store")}</p>
                  {shops.map((s) => (
                    <Line key={s.channel_account_id} label={`${s.shop_name}${s.store_code ? ` · ${s.store_code}` : ""}`} hint={`${t("Ditahan Shopee", "Held by Shopee")} ${s.pending === null ? "–" : formatIDR(s.pending)}`} value={s.balance === null ? "–" : formatIDR(s.balance)} />
                  ))}
                </div>
              )}
            </div>
          </section>

          <section id="balance-detail" className="scroll-mt-20 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="inline-flex gap-1 rounded-xl bg-[#EEF2F6] p-1" role="tablist">
                {(
                  [
                    ["orders", t("Per pesanan", "Per order")],
                    ["movements", t("Mutasi saldo", "Balance movements")],
                  ] as const
                ).map(([id, label]) => (
                  <button
                    key={id}
                    type="button"
                    role="tab"
                    aria-selected={view === id}
                    onClick={() => setView(id)}
                    className={cn("rounded-lg px-4 py-1.5 text-[13px] font-semibold", view === id ? "bg-white text-[#0F172A] shadow-sm" : "text-[#64748B] hover:text-[#0F172A]")}
                  >
                    {label}
                  </button>
                ))}
              </div>
              <label className="relative w-full sm:w-72">
                <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-[#94A3B8]" />
                <input
                  type="search"
                  value={draft}
                  onChange={(e) => setDraft(e.target.value)}
                  aria-label={t("Cari", "Search")}
                  placeholder={view === "orders" ? t("Cari no. pesanan", "Search order no.") : t("Cari no. pesanan atau keterangan", "Search order no. or description")}
                  className="h-9 w-full rounded-xl border border-[#DCE3EE] bg-white pr-3 pl-8 text-[13px]"
                />
              </label>
            </div>
            <div className="flex flex-wrap gap-1.5">
              {view === "orders"
                ? ([["CHECK", `${t("Perlu dicek", "To check")} ${formatNumber(toCheck)}`], ["", t("Semua", "All")], ["MATCHED", `${STATUS.MATCHED.label} ${formatNumber(group("MATCHED").orders)}`], ["WAITING", `${STATUS.WAITING.label} ${formatNumber(group("WAITING").orders)}`], ["UNKNOWN", `${STATUS.UNKNOWN.label} ${formatNumber(group("UNKNOWN").orders)}`]] as const)
                    .filter(([id]) => id !== "UNKNOWN" || group("UNKNOWN").orders > 0)
                    .map(([id, label]) => (
                      <button key={id || "all"} type="button" aria-pressed={status === id} onClick={() => setStatus(id)} className={chip(status === id)}>
                        {label}
                      </button>
                    ))
                : (["", ...(Object.keys(CATEGORY) as Category[]).filter((c) => c === category || b.movements.some((m) => m.category === c))] as const).map((id) => (
                    <button key={id || "all"} type="button" aria-pressed={category === id} onClick={() => setCategory(id)} className={chip(category === id)}>
                      {id ? CATEGORY[id] : t("Semua", "All")}
                    </button>
                  ))}
            </div>
            {!!total && total > 2000 && <p className="text-[12.5px] text-[#64748B]">{t("Menampilkan 2.000 dari {n} baris. Persempit periode untuk melihat semuanya.", "Showing 2,000 of {n} rows. Narrow the period to see them all.", { n: formatNumber(total) })}</p>}
            {view === "orders" ? (
              <EnterpriseDataTable
                data={orders.data?.items ?? []}
                columns={orderColumns}
                getRowId={(r) => r.order_id}
                exportFilename="rekonsiliasi-saldo-pesanan.csv"
                isLoading={orders.isLoading}
                error={orders.error}
                onRetry={() => orders.refetch()}
                emptyTitle={status === "CHECK" ? t("Tidak ada pesanan yang perlu dicek", "No orders to check") : t("Tidak ada pesanan pada pilihan ini", "No orders for this selection")}
                emptyDescription={status === "CHECK" ? t("Dana semua pesanan yang sudah dilepas sesuai dengan catatan PROViO.", "The funds of every released order match PROViO's records.") : t("Coba periode atau status lain.", "Try another period or status.")}
              />
            ) : (
              <EnterpriseDataTable
                data={movements.data?.items ?? []}
                columns={movementColumns}
                getRowId={(r) => r.id}
                exportFilename="mutasi-saldo-penjual.csv"
                isLoading={movements.isLoading}
                error={movements.error}
                onRetry={() => movements.refetch()}
                emptyTitle={t("Tidak ada mutasi pada pilihan ini", "No movements for this selection")}
                emptyDescription={t("Coba periode atau jenis lain.", "Try another period or type.")}
              />
            )}
          </section>
        </>
      )}
    </div>
  );
}
