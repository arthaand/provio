"use client";

import { useQuery } from "@tanstack/react-query";
import { api, errorMessage } from "@/lib/api/client";

// Settings > Laporan Email. Contract: services/api/internal/reports.

export type ReportFrequency = "DAILY" | "WEEKLY" | "MONTHLY";

export type ReportConfig = {
  id: string;
  name: string;
  enabled: boolean;
  frequency: ReportFrequency;
  /** 0–23, WIB. */
  send_hour: number;
  /** 1 = Senin … 7 = Minggu (WEEKLY). MONTHLY goes on the 1st. */
  weekday: number;
  /** Empty = every store. */
  store_ids: string[];
  /** Master products; empty = every product. */
  product_ids: string[];
  items: string[];
  recipients: string[];
  /** Loss alert: products losing money on each of the last this many days (2–14). */
  loss_streak_days: number;
};

export type ReportDelivery = {
  kind: "SCHEDULED" | "TEST";
  period_from: string;
  period_to: string;
  status: "SENDING" | "SENT" | "FAILED";
  sent_to: string[];
  failed_to: string[];
  error: string;
  at: string;
};

export type SavedReport = ReportConfig & {
  /** Names of product_ids; deleted products are missing. */
  product_names: Record<string, string>;
  next_send_at: string | null;
  last_delivery: ReportDelivery | null;
  updated_by: string;
  updated_at: string;
};

export type ReportSection = {
  key: string;
  label: string;
  module: string;
  items: { key: string; label: string }[];
  /** Only for reports limited to chosen products. */
  products_only: boolean;
};

export type ReportsState = {
  reports: SavedReport[];
  catalog: ReportSection[];
  /** The days a report of each frequency made today covers. */
  periods_today: Record<ReportFrequency, string>;
  email_ready: boolean;
  sender: string;
  scheduler_running: boolean;
};

export type ReportTestResult = { subject: string; sent_to: string[]; failed_to: string[]; error: string };

export const reportKeys = { all: ["settings", "reports"] as const };

export function useReports(enabled: boolean) {
  return useQuery({ queryKey: reportKeys.all, queryFn: () => api<ReportsState>("/settings/reports"), enabled });
}

export type ReportProduct = { id: string; sku: string; name: string; image_url: string; sold_30d: number };

/** What a report of the stores (empty = all) can be limited to, best sellers first. */
export function useReportProducts(storeIds: string[]) {
  const ids = [...storeIds].sort();
  const query = ids.map((id) => `store_id=${encodeURIComponent(id)}`).join("&");
  return useQuery({
    queryKey: [...reportKeys.all, "products", ids],
    queryFn: () => api<{ items: ReportProduct[] }>(`/settings/reports/products${query && `?${query}`}`),
    staleTime: 5 * 60_000,
  });
}

/** Only the fields the API accepts; saved reports carry more. */
function body(c: ReportConfig): ReportConfig {
  const { id, name, enabled, frequency, send_hour, weekday, store_ids, product_ids, items, recipients, loss_streak_days } = c;
  return { id, name, enabled, frequency, send_hour, weekday, store_ids, product_ids, items, recipients, loss_streak_days: loss_streak_days || 3 };
}

export const saveReport = (c: ReportConfig) =>
  api<{ id: string }>(c.id ? `/settings/reports/${c.id}` : "/settings/reports", { method: c.id ? "PUT" : "POST", body: body(c) });

export const deleteReport = (id: string) => api<void>(`/settings/reports/${id}`, { method: "DELETE" });

export const previewReport = (c: ReportConfig) => api<{ subject: string; html: string }>("/settings/reports/preview", { method: "POST", body: body(c) });

export const testReport = (c: ReportConfig, to: "SELF" | "RECIPIENTS") =>
  api<ReportTestResult>("/settings/reports/test", { method: "POST", body: { report: body(c), to } });

/** The API prefixes its messages with the kind of error. */
export function reportError(err: unknown): string {
  const text = errorMessage(err).replace(/^(invalid input|precondition failed): /i, "");
  return text.charAt(0).toUpperCase() + text.slice(1);
}
