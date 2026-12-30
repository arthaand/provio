// Typed client for /api/v1/affiliate (PROViO Affiliate Partner Portal).
import { api, ApiError } from "@/lib/api/client";

type Method = "GET" | "POST" | "PUT" | "DELETE";

export async function aff<T>(
  path: string,
  opts: {
    method?: Method;
    body?: unknown;
    query?: Record<string, string>;
  } = {},
): Promise<T> {
  try {
    return await api<T>(`/affiliate${path}`, opts);
  } catch (err) {
    if (
      err instanceof ApiError &&
      err.status === 401 &&
      typeof window !== "undefined" &&
      !path.startsWith("/auth/")
    ) {
      window.location.assign(
        `/affiliate/login?next=${encodeURIComponent(window.location.pathname)}`,
      );
    }
    throw err;
  }
}

export function affErrorMessage(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.status === 0) return err.message;
    return err.message || `HTTP ${err.status}`;
  }
  return "Terjadi kesalahan yang tidak terduga.";
}

export function formatIDR(amount: number): string {
  return new Intl.NumberFormat("id-ID", {
    style: "currency",
    currency: "IDR",
    maximumFractionDigits: 0,
  }).format(amount || 0);
}

export function formatDateID(iso: string | null | undefined): string {
  if (!iso) return "-";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "-";
  return new Intl.DateTimeFormat("id-ID", {
    day: "2-digit",
    month: "short",
    year: "numeric",
  }).format(d);
}

export function formatDateTimeID(iso: string | null | undefined): string {
  if (!iso) return "-";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "-";
  return new Intl.DateTimeFormat("id-ID", {
    day: "2-digit",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  }).format(d);
}

export type AffiliatePartner = {
  id: string;
  email: string;
  full_name: string;
  phone: string;
  referral_code: string;
  commission_pct: number;
  bank_name: string;
  bank_account_no: string;
  bank_account_holder: string;
  status: string;
  last_login_at: string | null;
  created_at: string;
};

export type AffiliateReferral = {
  id: string;
  merchant_name: string;
  referred_email: string;
  status: string;
  created_at: string;
};

export type AffiliateCommission = {
  id: string;
  invoice_no: string;
  merchant_name?: string;
  commission_seq?: number;
  max_commissions?: number;
  gross_amount: number;
  commission_pct: number;
  commission_amount: number;
  status: string;
  transaction_at?: string;
  created_at: string;
};

export type AffiliatePayout = {
  id: string;
  amount: number;
  bank_name: string;
  bank_account_no: string;
  bank_account_holder: string;
  status: string;
  notes: string;
  requested_at: string;
  paid_at: string | null;
};

export type AffiliateTrendPoint = {
  date: string;
  clicks: number;
  referrals: number;
  commission: number;
};

export type AffiliateDashboardStats = {
  total_clicks: number;
  total_referrals: number;
  active_subscribers: number;
  total_commission: number;
  pending_commission: number;
  approved_balance: number;
  total_paid_out: number;
  available_balance: number;
  daily_trend: AffiliateTrendPoint[];
  recent_referrals: AffiliateReferral[];
  recent_commissions: AffiliateCommission[];
};

export type AffiliateMeResponse = {
  partner: AffiliatePartner;
  min_payout_amount: number;
};

export type AffiliateDashboardResponse = {
  partner: AffiliatePartner;
  stats: AffiliateDashboardStats;
  min_payout_amount: number;
};
