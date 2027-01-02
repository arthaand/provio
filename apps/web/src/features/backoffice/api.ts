// Typed client for /api/v1/backoffice (PROViO platform backoffice).
import { api, ApiError } from "@/lib/api/client";

type Method = "GET" | "POST" | "PUT" | "DELETE";

export async function bo<T>(
  path: string,
  opts: {
    method?: Method;
    body?: unknown;
    query?: Record<string, string>;
  } = {},
): Promise<T> {
  try {
    return await api<T>(`/backoffice${path}`, opts);
  } catch (err) {
    if (
      err instanceof ApiError &&
      err.status === 401 &&
      typeof window !== "undefined" &&
      !path.startsWith("/auth/login")
    ) {
      window.location.assign(
        `/backoffice/login?next=${encodeURIComponent(window.location.pathname)}`,
      );
    }
    throw err;
  }
}

export function boErrorMessage(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.status === 0) return err.message;
    if (err.status === 403)
      return "Role Anda tidak memiliki akses ke menu ini.";
    return err.message || `HTTP ${err.status}`;
  }
  return "Terjadi kesalahan yang tidak terduga.";
}

export type ListResponse<T> = { data: T[] };

export type MenuDef = {
  code: string;
  name: string;
  path: string;
  group: string;
};

export type Admin = {
  id: string;
  email: string;
  full_name: string;
  role_id: string;
  role_code: string;
  role_name: string;
  status: "ACTIVE" | "DISABLED";
  menus: string[];
  last_login_at: string | null;
  created_at: string;
};

export type MeResponse = { admin: Admin; menus: MenuDef[] };

export function canAccess(admin: Admin | undefined, menu: string): boolean {
  if (!admin) return false;
  return admin.role_code === "SUPER_ADMIN" || admin.menus.includes(menu);
}

export type Plan = {
  id: string;
  code: string;
  name: string;
  description: string;
  price_monthly: number;
  price_yearly: number;
  price_quarterly: number;
  price_semiannual: number;
  max_users: number;
  max_stores: number;
  max_orders_monthly: number;
  retention_months: number;
  modules: string[];
  is_active: boolean;
  sort_order: number;
  subscriber_count: number;
  created_at: string;
  updated_at: string;
};

export type MerchantRow = {
  id: string;
  name: string;
  status: "ACTIVE" | "SUSPENDED" | "CLOSED";
  owner_email: string;
  member_count: number;
  store_count: number;
  order_count: number;
  created_at: string;
  plan_id: string | null;
  plan_code: string | null;
  plan_name: string | null;
  billing_period: "MONTHLY" | "QUARTERLY" | "SEMIANNUAL" | "YEARLY" | null;
  subscription_status: "TRIAL" | "ACTIVE" | "EXPIRED" | "CANCELLED" | null;
  started_at: string | null;
  expires_at: string | null;
  last_login_at: string | null;
  total_paid: number;
};

export type MerchantMember = {
  email: string;
  role_name: string;
  status: string;
  created_at: string;
};

export type Transaction = {
  id: string;
  invoice_no: string;
  merchant_id: string | null;
  merchant_name: string;
  plan_name: string;
  type: "SUBSCRIPTION" | "RENEWAL" | "UPGRADE" | "TOPUP" | "REFUND";
  description: string;
  amount: number;
  payment_provider: string;
  payment_method: string;
  payment_reference: string;
  status: "PENDING" | "PAID" | "FAILED" | "REFUNDED" | "CANCELLED";
  paid_at: string | null;
  created_by: string;
  created_at: string;
};

export type Ticket = {
  id: string;
  ticket_no: string;
  merchant_id: string | null;
  merchant_name: string;
  user_email: string;
  subject: string;
  message: string;
  category: string;
  priority: "LOW" | "MEDIUM" | "HIGH";
  status: "OPEN" | "IN_PROGRESS" | "RESOLVED" | "CLOSED";
  reply_count: number;
  created_at: string;
  updated_at: string;
};

export type TicketReply = {
  id: number;
  author_type: "ADMIN" | "USER";
  author_name: string;
  message: string;
  created_at: string;
};
export type TicketDetail = Ticket & { replies: TicketReply[] };

export type Feedback = {
  id: string;
  merchant_name: string;
  user_email: string;
  csat_score: number;
  nps_score: number;
  ux_score: number;
  csat_comment: string;
  general_comment: string;
  reviewed_at: string | null;
  created_at: string;
};

export type FeedbackSummary = {
  total: number;
  avg_csat: number;
  avg_ux: number;
  nps: number;
  promoters: number;
  passives: number;
  detractors: number;
  unreviewed: number;
};

export type BlogPost = {
  id: string;
  slug: string;
  title: string;
  category: string;
  author: string;
  excerpt: string;
  content: string;
  status: "DRAFT" | "PUBLISHED" | "ARCHIVED";
  published_at: string | null;
  created_at: string;
  updated_at: string;
};

export type Role = {
  id: string;
  code: string;
  name: string;
  description: string;
  is_system: boolean;
  menus: string[];
  admin_count: number;
  created_at: string;
};

export type AuditEntry = {
  id: number;
  admin_email: string;
  action: string;
  target: string;
  detail: string;
  created_at: string;
};

export type Insight = {
  stats: {
    total_merchants: number;
    active_merchants: number;
    suspended_merchants: number;
    total_users: number;
    new_merchants_30d: number;
    active_subscriptions: number;
    trial_subscriptions: number;
    expiring_in_7d: number;
    mrr: number;
    revenue_total: number;
    revenue_30d: number;
    pending_payments: number;
    open_tickets: number;
    avg_csat: number;
    active_session_users: number;
    logins_last_hour: number;
  };
  revenue_chart: { day: string; revenue: number; new_merchants: number }[];
  login_chart: { hour: string; logins: number }[];
  plan_shares: { plan_name: string; count: number }[];
  activities: {
    kind: string;
    title: string;
    detail: string;
    created_at: string;
  }[];
};

/** Display name of a module code (PROViO and legacy SENTRIX are shown as "Inventory"). */
export function moduleLabel(code: string): string {
  if (code === "SENTRIX" || code === "PROVIO") return "Inventory";
  return PROVIO_MODULES.find((m) => m.code === code)?.label ?? code;
}

export const PROVIO_MODULES = [
  { code: "PROVIO", label: "Inventory" },
  { code: "COMMERCE", label: "Commerce" },
  { code: "PROCURE", label: "Procure" },
  { code: "INSIGHT", label: "Insight" },
  { code: "GROWTH", label: "Growth" },
  { code: "FINANCE", label: "Finance" },
] as const;

const rupiah = new Intl.NumberFormat("id-ID", {
  style: "currency",
  currency: "IDR",
  maximumFractionDigits: 0,
});
export const formatRupiah = (n: number | null | undefined) =>
  n === null || n === undefined ? "—" : rupiah.format(n);

const rupiahUnit = new Intl.NumberFormat("id-ID", {
  style: "currency",
  currency: "IDR",
  minimumFractionDigits: 0,
  maximumFractionDigits: 2,
});
/** Unit prices that can be below Rp 1 or fractional (e.g. Rp 3,5 per pesanan). */
export const formatRupiahUnit = (n: number | null | undefined) =>
  n === null || n === undefined || !Number.isFinite(n)
    ? "—"
    : rupiahUnit.format(n);

const dateOnly = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium" });
export function formatDate(v: string | null | undefined): string {
  if (!v) return "—";
  const d = new Date(v);
  return Number.isNaN(d.getTime()) ? "—" : dateOnly.format(d);
}

export function daysUntil(v: string | null | undefined): number | null {
  if (!v) return null;
  const d = new Date(v).getTime();
  if (Number.isNaN(d)) return null;
  return Math.ceil((d - Date.now()) / 86_400_000);
}

/** Client-side mirror of the server password policy. */
export function passwordProblem(pw: string): string | null {
  if (
    pw.length < 8 ||
    !/[A-Z]/.test(pw) ||
    !/[a-z]/.test(pw) ||
    !/[0-9]/.test(pw) ||
    !/[^A-Za-z0-9\s]/.test(pw)
  ) {
    return "Minimal 8 karakter dengan huruf besar, huruf kecil, angka, dan karakter spesial.";
  }
  return null;
}

/* ------------------------------------------------------------ billing periods */

export type BillingPeriod = "MONTHLY" | "QUARTERLY" | "SEMIANNUAL" | "YEARLY";

export const BILLING_PERIODS: { value: BillingPeriod; label: string; months: number; unit: string }[] = [
  { value: "MONTHLY", label: "Bulanan", months: 1, unit: "bulan" },
  { value: "QUARTERLY", label: "3 Bulan", months: 3, unit: "3 bulan" },
  { value: "SEMIANNUAL", label: "6 Bulan", months: 6, unit: "6 bulan" },
  { value: "YEARLY", label: "1 Tahun", months: 12, unit: "tahun" },
];

export const periodInfo = (p: string | null | undefined) => BILLING_PERIODS.find((x) => x.value === p) ?? BILLING_PERIODS[0];

type PeriodPrices = { price_monthly: number; price_quarterly?: number; price_semiannual?: number; price_yearly: number };

/** Price of one period; a 0 period price means monthly x months (no discount). */
export function periodPrice(p: PeriodPrices, period: BillingPeriod): number {
  const set = period === "QUARTERLY" ? p.price_quarterly : period === "SEMIANNUAL" ? p.price_semiannual : period === "YEARLY" ? p.price_yearly : p.price_monthly;
  return set && set > 0 ? set : p.price_monthly * periodInfo(period).months;
}

/* ------------------------------------------------------------ payment methods */

const BANKS: Record<string, string> = { bca: "BCA", bni: "BNI", bri: "BRI", mandiri: "Mandiri", permata: "Permata", cimb: "CIMB Niaga", bsi: "BSI", danamon: "Danamon", seabank: "SeaBank" };
const METHOD: Record<string, string> = {
  gopay: "GoPay",
  shopeepay: "ShopeePay",
  qris: "QRIS",
  credit_card: "Kartu Kredit/Debit",
  echannel: "Mandiri Bill",
  akulaku: "Akulaku",
  kredivo: "Kredivo",
  bca_klikpay: "BCA KlikPay",
  cimb_clicks: "CIMB Clicks",
  danamon_online: "Danamon Online",
  // channels recorded manually by an admin
  transfer: "Transfer Bank",
  virtual_account: "Virtual Account",
  manual: "Manual",
};

/** Human label for a payment method code such as "bank_transfer/bca" or "qris/gopay". */
export function paymentMethodLabel(code: string | null | undefined): string {
  if (!code) return "—";
  const [type, sub = ""] = code.toLowerCase().split("/");
  if (type === "bank_transfer") return sub ? `Virtual Account ${BANKS[sub] ?? sub.toUpperCase()}` : "Virtual Account";
  if (type === "cstore") return sub ? sub.charAt(0).toUpperCase() + sub.slice(1) : "Gerai retail";
  if (type === "qris") return sub ? `QRIS (${METHOD[sub] ?? sub})` : "QRIS";
  if (type === "credit_card") return sub ? `Kartu Kredit/Debit ${BANKS[sub] ?? sub.toUpperCase()}` : "Kartu Kredit/Debit";
  return METHOD[type] ?? code.replaceAll("_", " ");
}

/** Method shown for an invoice: the channel used, or a hint while unpaid. */
export function invoiceMethod(t: { payment_method: string; payment_provider: string; status: string }): string {
  if (t.payment_method) return paymentMethodLabel(t.payment_method);
  if (t.payment_provider !== "MIDTRANS") return paymentMethodLabel(t.payment_provider);
  return t.status === "PENDING" ? "Belum dipilih" : "—";
}

/** "2 bulan", "1 tahun", "2 tahun", "18 bulan"; 0 = kept forever. */
export function retentionLabel(months: number | null | undefined): string {
  if (!months) return "selamanya";
  if (months % 12 === 0) return `${months / 12} tahun`;
  return `${months} bulan`;
}

export type AnalyticsCount = { key: string; views: number; visitors: number };
export type SiteAnalytics = {
  days: number;
  views: number;
  visitors: number;
  views_today: number;
  visitors_today: number;
  signups: number;
  bot_hits: number;
  daily: { date: string; views: number; visitors: number; signups: number }[];
  /** Today by hour (WIB); only when days is 1. */
  hourly: { hour: string; views: number; visitors: number }[];
  pages: AnalyticsCount[];
  referrers: AnalyticsCount[];
  campaigns: AnalyticsCount[];
  devices: AnalyticsCount[];
  browsers: AnalyticsCount[];
  bots: { bot: string; hits: number; last_seen: string; top_path: string }[];
};
