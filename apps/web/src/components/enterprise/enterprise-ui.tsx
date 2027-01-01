"use client";

import { useIsFetching } from "@tanstack/react-query";
import {
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  ChevronDown,
  Download,
  Inbox,
  LoaderCircle,
  RotateCcw,
  Search,
  SlidersHorizontal,
  TriangleAlert,
  X,
} from "lucide-react";
import { Fragment, useEffect, useMemo, useRef, useState } from "react";
import { AutoMobilePageHero } from "@/components/enterprise/mobile-page-hero";
import { translateUI } from "@/lib/i18n/auto-translate";
import { useLocale } from "@/lib/i18n/locale-context";
import { escapeCsvCell } from "@/lib/utils/csv-sanitize";
import { TablePagination } from "@/components/enterprise/table-pagination";
import { cn, formatNumber } from "@/lib/utils/format";

/* ==================== PAGE HEADER ==================== */

export function EnterprisePageHeader({
  category,
  title,
  description,
  actions,
  shortOnPhone = false,
  hideTextOnPhone = false,
  phonePeriod = false,
  phoneStore = true,
  hideActionsOnPhone = false,
}: {
  category?: string;
  title: string;
  description: string;
  actions?: React.ReactNode;
  /** Leaves the category and description out on phones, so the figures come first. */
  shortOnPhone?: boolean;
  /** @deprecated Phones always show the blue title banner instead of this text block. */
  hideTextOnPhone?: boolean;
  /** Banner chip with the shared period (bottom dock). Only for pages that read `useDashboardDate()`. */
  phonePeriod?: boolean;
  /** Banner chip with the selected seller store (default on; hidden automatically on settings/profile). */
  phoneStore?: boolean;
  /** Hides `actions` on phones, e.g. when they are only filters already offered by the bottom dock. */
  hideActionsOnPhone?: boolean;
}) {
  const { locale } = useLocale();
  void hideTextOnPhone;
  const translatedTitle = translateUI(title, locale);
  return (
    <div className="mb-5 flex flex-col justify-between gap-3 max-sm:mb-4 sm:flex-row sm:items-center">
      {/* Phones: standard blue banner with the menu name (MobilePageHero). */}
      <AutoMobilePageHero title={translatedTitle} period={phonePeriod} store={phoneStore} />
      {/* From sm up: category, title and description. On phones kept for screen readers only. */}
      <div className="max-sm:sr-only">
        {category && (
          <p className={cn("mb-1 text-[11px] font-semibold tracking-[0.04em] text-[#8E8E93] uppercase", shortOnPhone && "hidden sm:block")}>
            {category}
          </p>
        )}
        <h1 className={cn("leading-tight font-bold tracking-[-0.022em] text-[#1D1D1F] sm:text-[26px]", shortOnPhone ? "text-[20px]" : "text-[24px]")}>
          {translatedTitle}
        </h1>
        <p className={cn("mt-1 max-w-3xl text-[13px] leading-relaxed text-[#6E6E73]", shortOnPhone && "hidden sm:block")}>
          {translateUI(description, locale)}
        </p>
      </div>
      {actions && (
        <div className={cn("flex flex-wrap items-center gap-2.5", hideActionsOnPhone && "max-sm:hidden")}>{actions}</div>
      )}
    </div>
  );
}

/* ==================== KPI STRIP ==================== */

export function EnterpriseKpiCard({
  label,
  value,
  subtext,
  trend,
  trendPositive = true,
  icon,
  tone = "default",
}: {
  label: string;
  value: string;
  subtext?: string;
  trend?: string;
  trendPositive?: boolean;
  icon?: React.ReactNode;
  tone?: "default" | "blue" | "amber" | "red" | "emerald";
}) {
  const { locale } = useLocale();
  // Solid system-colour tiles, as in macOS System Settings.
  const iconBg =
    tone === "red"
      ? "bg-[#FF3B30] text-white"
      : tone === "amber"
        ? "bg-[#FF9500] text-white"
        : tone === "emerald"
          ? "bg-[#34C759] text-white"
          : "bg-[#007AFF] text-white";

  return (
    <div className="flex items-start justify-between gap-3 rounded-2xl border border-black/[0.06] bg-white p-4 shadow-xs">
      <div className="min-w-0">
        <p className="truncate text-[12px] font-medium text-[#6E6E73]">{translateUI(label, locale)}</p>
        <p className="mt-1 text-[22px] leading-tight font-semibold tracking-[-0.02em] text-[#1D1D1F] tabular-nums">
          {value}
        </p>
        {(trend || subtext) && (
          <div className="mt-1.5 flex flex-wrap items-center gap-1.5 text-[11.5px]">
            {trend && (
              <span
                className={cn(
                  "rounded-md px-1.5 py-0.5 font-semibold",
                  trendPositive ? "bg-[#ECFDF5] text-[#059669]" : "bg-[#FEF2F2] text-[#DC2626]",
                )}
              >
                {trend}
              </span>
            )}
            {subtext && <span className="truncate text-[#64748B]">{translateUI(subtext, locale)}</span>}
          </div>
        )}
      </div>
      {icon && (
        <span className={cn("flex h-8 w-8 shrink-0 items-center justify-center rounded-lg shadow-xs", iconBg)}>{icon}</span>
      )}
    </div>
  );
}

/* ==================== STATUS BADGE ==================== */

const STATUS_MAP: Record<string, { bg: string; label?: string }> = {
  SYNCED: { bg: "bg-[#DCFCE7] text-[#15803D]", label: "Synced" },
  CONNECTED: { bg: "bg-[#DCFCE7] text-[#15803D]", label: "Connected" },
  HEALTHY: { bg: "bg-[#DCFCE7] text-[#15803D]", label: "Healthy" },
  ACTIVE: { bg: "bg-[#DCFCE7] text-[#15803D]", label: "Active" },
  APPROVED: { bg: "bg-[#DCFCE7] text-[#15803D]", label: "Approved" },
  APPLIED: { bg: "bg-[#DCFCE7] text-[#15803D]", label: "Applied" },
  COMPLETED: { bg: "bg-[#DCFCE7] text-[#15803D]", label: "Completed" },
  COMMITTED: { bg: "bg-[#DCFCE7] text-[#15803D]", label: "Fulfilled" },
  MATCHED: { bg: "bg-[#DCFCE7] text-[#15803D]", label: "Matched" },
  RESOLVED: { bg: "bg-[#DCFCE7] text-[#15803D]", label: "Resolved" },
  RECEIVED: { bg: "bg-[#DCFCE7] text-[#15803D]", label: "Received" },
  CONFIRMED: { bg: "bg-[#DCFCE7] text-[#15803D]", label: "Confirmed (API)" },
  ESTIMATED: { bg: "bg-[#FEF3C7] text-[#B45309]", label: "Estimated" },
  INCOMPLETE: { bg: "bg-[#FEE2E2] text-[#B91C1C]", label: "Incomplete (Missing HPP/SKU)" },
  READY_TO_SHIP: { bg: "bg-[#CCE4FF] text-[#0062CC]", label: "Ready to Ship" },
  PROCESSED: { bg: "bg-[#CCE4FF] text-[#0062CC]", label: "Processed" },
  PICKING: { bg: "bg-[#E0E7FF] text-[#4338CA]", label: "Picking" },
  PACKING: { bg: "bg-[#E0E7FF] text-[#4338CA]", label: "Packing" },
  SHIPPED: { bg: "bg-[#CCE4FF] text-[#0062CC]", label: "Shipped" },
  DELIVERED: { bg: "bg-[#DCFCE7] text-[#15803D]", label: "Delivered" },
  SPLIT_WAREHOUSE: { bg: "bg-[#FEF3C7] text-[#B45309]", label: "Split Fulfillment" },
  TO_RETURN: { bg: "bg-[#FEE2E2] text-[#B91C1C]", label: "Return / Refund" },
  SUSPENDED: { bg: "bg-[#F1F5F9] text-[#64748B]", label: "Deactivated" },
  POSTED: { bg: "bg-[#DCFCE7] text-[#15803D]", label: "Posted to Inventory" },
  ORDERED: { bg: "bg-[#CCE4FF] text-[#0062CC]", label: "Ordered (Incoming)" },
  PARTIALLY_RECEIVED: { bg: "bg-[#FEF3C7] text-[#B45309]", label: "Partially Received" },
  CANCELLED: { bg: "bg-[#F1F5F9] text-[#64748B]", label: "Cancelled" },
  BLACKLISTED: { bg: "bg-[#FEE2E2] text-[#B91C1C]", label: "Blacklisted" },
  FAST_MOVING: { bg: "bg-[#CCE4FF] text-[#0062CC]", label: "Fast Moving" },
  PROCESSING: { bg: "bg-[#CCE4FF] text-[#0062CC]", label: "Processing" },
  IN_PROGRESS: { bg: "bg-[#CCE4FF] text-[#0062CC]", label: "In Progress" },
  IN_TRANSIT: { bg: "bg-[#CCE4FF] text-[#0062CC]", label: "In Transit" },
  PENDING: { bg: "bg-[#FEF3C7] text-[#B45309]", label: "Pending" },
  PENDING_APPROVAL: { bg: "bg-[#FEF3C7] text-[#B45309]", label: "Pending Approval" },
  DEGRADED: { bg: "bg-[#FEF3C7] text-[#B45309]", label: "Degraded" },
  RATE_LIMITED: { bg: "bg-[#FEF3C7] text-[#B45309]", label: "Rate Limited" },
  LOW_STOCK: { bg: "bg-[#FEF3C7] text-[#B45309]", label: "Low Stock" },
  SLOW_MOVING: { bg: "bg-[#FEF3C7] text-[#B45309]", label: "Slow Moving" },
  INVESTIGATING: { bg: "bg-[#FEF3C7] text-[#B45309]", label: "Investigating" },
  DRAFT: { bg: "bg-[#F1F5F9] text-[#475569]", label: "Draft" },
  RELEASED: { bg: "bg-[#F1F5F9] text-[#475569]", label: "Released" },
  PAUSED: { bg: "bg-[#F1F5F9] text-[#475569]", label: "Paused" },
  INACTIVE: { bg: "bg-[#F1F5F9] text-[#475569]", label: "Inactive" },
  EXPIRED: { bg: "bg-[#F1F5F9] text-[#475569]", label: "Expired" },
  FAILED: { bg: "bg-[#FEE2E2] text-[#B91C1C]", label: "Failed" },
  CONFLICT: { bg: "bg-[#FEE2E2] text-[#B91C1C]", label: "Conflict" },
  DISCREPANCY: { bg: "bg-[#FEE2E2] text-[#B91C1C]", label: "Discrepancy" },
  MISMATCHED: { bg: "bg-[#FEE2E2] text-[#B91C1C]", label: "Mismatched" },
  OUT_OF_STOCK: { bg: "bg-[#FEE2E2] text-[#B91C1C]", label: "Out of Stock" },
  DEAD_STOCK: { bg: "bg-[#FEE2E2] text-[#B91C1C]", label: "Dead Stock" },
  REJECTED: { bg: "bg-[#FEE2E2] text-[#B91C1C]", label: "Rejected" },
  ERROR: { bg: "bg-[#FEE2E2] text-[#B91C1C]", label: "Error" },
  DLQ: { bg: "bg-[#FEE2E2] text-[#B91C1C]", label: "Dead Letter" },
  COMPLETED_WITH_ERRORS: { bg: "bg-[#FEF3C7] text-[#B45309]", label: "Completed with Errors" },
  DISCONNECTED: { bg: "bg-[#F1F5F9] text-[#64748B]", label: "Disconnected" },
  VALIDATED: { bg: "bg-[#DCFCE7] text-[#15803D]", label: "Validated" },
  SUCCESS: { bg: "bg-[#DCFCE7] text-[#15803D]", label: "Success" },
  UNMAPPED: { bg: "bg-[#FEF3C7] text-[#B45309]", label: "Unmapped" },
  OPEN: { bg: "bg-[#FEF3C7] text-[#B45309]", label: "Open Conflict" },
  MANUAL_REVIEW: { bg: "bg-[#E0E7FF] text-[#4338CA]", label: "Manual Review" },
};

export function EnterpriseStatusBadge({ status, label }: { status: string; label?: string }) {
  const key = status.toUpperCase().replace(/\s+/g, "_");
  const entry = STATUS_MAP[key] ?? { bg: "bg-[#F1F5F9] text-[#334155]" };
  return (
    <span className={cn("inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-medium whitespace-nowrap", entry.bg)}>
      {label ?? entry.label ?? status}
    </span>
  );
}

/* ==================== DETAIL DRAWER ==================== */

export function DetailDrawer({
  open,
  onClose,
  title,
  subtitle,
  badge,
  children,
  footer,
  centered = false,
}: {
  open: boolean;
  onClose: () => void;
  title: string;
  subtitle?: string;
  badge?: React.ReactNode;
  children: React.ReactNode;
  footer?: React.ReactNode;
  /** Show as a centered dialog instead of a right-hand side panel. */
  centered?: boolean;
}) {
  useEffect(() => {
    if (!open) return;
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape") onClose();
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  if (!open) return null;

  return (
    <div
      className={cn("fixed inset-0 z-50 flex", centered ? "items-center justify-center p-3 sm:p-6" : "justify-end")}
      role="dialog"
      aria-modal="true"
      aria-label={title}
    >
      <div className={cn("fixed inset-0", centered ? "bg-black/35 backdrop-blur-[2px]" : "bg-black/20")} onClick={onClose} />
      <div
        className={cn(
          "relative z-10 flex w-full max-w-xl flex-col overflow-hidden border-black/[0.1] bg-white/95 shadow-xl backdrop-blur-2xl",
          centered
            ? "max-h-[min(88vh,760px)] rounded-2xl border shadow-2xl"
            : "m-0 h-full sm:m-2 sm:h-[calc(100%-1rem)] sm:rounded-2xl sm:border",
        )}
      >
        <div className="flex items-start justify-between gap-4 border-b border-black/[0.08] px-5 py-3.5">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="truncate text-[15px] font-semibold tracking-[-0.01em] text-[#1D1D1F]">{title}</h2>
              {badge}
            </div>
            {subtitle && <p className="mt-0.5 text-[12px] text-[#6E6E73]">{subtitle}</p>}
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Tutup panel detail"
            className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-black/[0.06] text-black/50 transition hover:bg-black/[0.1] hover:text-black/70"
          >
            <X className="h-3.5 w-3.5" strokeWidth={2.5} />
          </button>
        </div>

        <div className="flex-1 space-y-5 overflow-y-auto px-5 py-5 text-[13px]">{children}</div>

        {footer && (
          <div className="flex items-center justify-end gap-2.5 border-t border-black/[0.08] bg-black/[0.02] px-5 py-3">
            {footer}
          </div>
        )}
      </div>
    </div>
  );
}

/* ==================== CONFIRMATION / APPROVAL DIALOG ==================== */

export function ConfirmDialog({
  open,
  onClose,
  onConfirm,
  title,
  description,
  confirmLabel = "Konfirmasi",
  cancelLabel = "Batal",
  tone = "primary",
  requireNote = false,
  notePlaceholder = "Masukkan catatan persetujuan / alasan audit...",
}: {
  open: boolean;
  onClose: () => void;
  onConfirm: (note: string) => void;
  title: string;
  description: string;
  confirmLabel?: string;
  cancelLabel?: string;
  tone?: "primary" | "danger";
  requireNote?: boolean;
  notePlaceholder?: string;
}) {
  const [note, setNote] = useState("");

  if (!open) return null;

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center p-4" role="alertdialog" aria-modal="true" aria-label={title}>
      <div className="fixed inset-0 bg-black/20" onClick={onClose} />
      <div
        className={cn(
          "relative z-10 w-full rounded-2xl border border-black/[0.1] bg-white/90 p-5 text-center shadow-xl backdrop-blur-2xl",
          requireNote ? "max-w-sm" : "max-w-[300px]",
        )}
      >
        <span
          className={cn(
            "mx-auto flex h-11 w-11 items-center justify-center rounded-xl text-white shadow-sm",
            tone === "danger" ? "bg-[#FF3B30]" : "bg-[#007AFF]",
          )}
          aria-hidden="true"
        >
          <TriangleAlert className="h-5 w-5" />
        </span>
        <h3 className="mt-3 text-[14px] font-semibold text-[#1D1D1F]">{title}</h3>
        <p className="mt-1 text-[12px] leading-relaxed text-[#3C3C43]/80">{description}</p>

        {requireNote && (
          <div className="mt-3 text-left">
            <label className="mb-1 block text-[11.5px] font-medium text-[#6E6E73]">
              Catatan audit <span className="text-[#FF3B30]">*</span>
            </label>
            <textarea
              rows={3}
              value={note}
              onChange={(e) => setNote(e.target.value)}
              placeholder={notePlaceholder}
              className="w-full rounded-lg border border-black/[0.12] bg-white px-2.5 py-2 text-[12.5px] text-[#1D1D1F]"
            />
          </div>
        )}

        <div className="mt-4 grid grid-cols-2 gap-2">
          <button
            type="button"
            onClick={onClose}
            className="h-8 rounded-lg bg-black/[0.06] text-[13px] font-medium text-[#1D1D1F] transition hover:bg-black/[0.1]"
          >
            {cancelLabel}
          </button>
          <button
            type="button"
            disabled={requireNote && note.trim().length < 3}
            onClick={() => {
              onConfirm(note.trim());
              setNote("");
            }}
            className={cn(
              "h-8 rounded-lg text-[13px] font-medium text-white shadow-xs transition disabled:cursor-not-allowed disabled:opacity-50",
              tone === "danger" ? "bg-[#FF3B30] hover:bg-[#E0352B]" : "bg-[#007AFF] hover:bg-[#0062CC]",
            )}
          >
            {confirmLabel}
          </button>
        </div>
      </div>
    </div>
  );
}

/* ==================== ENTERPRISE DATA TABLE ==================== */

export type TableColumn<T> = {
  key: string;
  header: string;
  align?: "left" | "right" | "center";
  sortValue?: (row: T) => string | number;
  csvValue?: (row: T) => string | number;
  render: (row: T) => React.ReactNode;
  /** Column width (CSS), used with fitWidth tables. */
  width?: string;
};

export type FilterDef = {
  key: string;
  label: string;
  options: { value: string; label: string }[];
};

export type BulkAction<T> = {
  label: string;
  tone?: "default" | "danger";
  onExecute: (rows: T[], clearSelection: () => void) => void;
};

export function exportRowsToCSV<T>(filename: string, columns: TableColumn<T>[], rows: T[]) {
  const headers = columns.map((c) => escapeCsvCell(c.header)).join(",");
  const lines = rows.map((row) =>
    columns
      .map((col) => {
        const raw = col.csvValue ? col.csvValue(row) : col.sortValue ? col.sortValue(row) : "";
        return escapeCsvCell(raw);
      })
      .join(","),
  );
  const csv = [headers, ...lines].join("\n");
  const blob = new Blob([csv], { type: "text/csv;charset=utf-8;" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename.endsWith(".csv") ? filename : `${filename}.csv`;
  a.click();
  URL.revokeObjectURL(url);
}

export function EnterpriseDataTable<T>({
  data,
  columns,
  getRowId,
  searchPlaceholder = "Cari SKU, nama produk, atau referensi...",
  searchMatcher,
  filters = [],
  filterMatcher,
  bulkActions = [],
  exportFilename = "PROVIO-export.csv",
  onRowClick,
  isLoading = false,
  error = null,
  onRetry,
  emptyTitle = "Tidak ada data yang cocok",
  emptyDescription = "Coba ubah kata kunci pencarian atau reset filter yang aktif.",
  toolbarRight,
  floatingBulkBar = false,
  defaultPageSize = 10,
  onFilteredChange,
  expandedRowId = null,
  renderExpanded,
  fitWidth = false,
  mobileCard: mobileCardProp,
  autoMobileCard = false,
  serverPagination,
}: {
  data: T[];
  columns: TableColumn<T>[];
  getRowId: (row: T) => string;
  searchPlaceholder?: string;
  searchMatcher?: (row: T, query: string) => boolean;
  filters?: FilterDef[];
  filterMatcher?: (row: T, activeFilters: Record<string, string>) => boolean;
  bulkActions?: BulkAction<T>[];
  exportFilename?: string;
  onRowClick?: (row: T) => void;
  isLoading?: boolean;
  error?: unknown;
  onRetry?: () => void;
  emptyTitle?: string;
  emptyDescription?: string;
  toolbarRight?: React.ReactNode;
  /** Show the bulk action bar floating at the bottom of the screen, so it stays in view while scrolling. */
  floatingBulkBar?: boolean;
  defaultPageSize?: number;
  onFilteredChange?: (rows: T[]) => void;
  /** Row whose detail opens inline under it (accordion); null = none. */
  expandedRowId?: string | null;
  /** Detail of the expanded row, rendered in a full-width row below it. */
  renderExpanded?: (row: T) => React.ReactNode;
  /** Fit the table to its container (no horizontal scroll; cells wrap). */
  fitWidth?: boolean;
  /** Below the md breakpoint, rows render as these cards instead of a table. */
  mobileCard?: (row: T) => React.ReactNode;
  /**
   * Without a mobileCard: build the phone card from the columns (first column as the
   * title, the others as "label … value", action columns at the bottom).
   */
  autoMobileCard?: boolean;
  /**
   * The rows are one page fetched from the server: show them all and let the footer
   * page through the server instead of slicing them again in the browser.
   */
  serverPagination?: {
    page: number;
    pages: number;
    total: number;
    pageSize: number;
    onPage: (page: number) => void;
    onPageSize?: (size: number) => void;
    pageSizes?: number[];
  };
}) {
  const { locale, t } = useLocale();
  const isActionCol = (c: TableColumn<T>) => /^actions?$|workflow|resolution/i.test(c.key);
  const mobileCard =
    mobileCardProp ??
    (autoMobileCard
      ? (row: T) => {
          const [first, ...rest] = columns;
          const fields = rest.filter((c) => !isActionCol(c));
          const actions = rest.filter(isActionCol);
          return (
            <div className="space-y-2">
              {first && <div className="min-w-0 text-[13px] [&_*]:max-w-full">{first.render(row)}</div>}
              {fields.length > 0 && (
                <dl className="divide-y divide-black/[0.05] rounded-xl bg-[#F8FAFC] px-3 py-1">
                  {fields.map((c) => (
                    <div key={c.key} className="flex items-center justify-between gap-3 py-1.5 text-[12.5px]">
                      <dt className="max-w-[45%] shrink-0 text-[10.5px] font-semibold tracking-[0.02em] text-[#94A3B8] uppercase">
                        {translateUI(c.header, locale)}
                      </dt>
                      <dd className="min-w-0 text-right [&_*]:max-w-full">{c.render(row)}</dd>
                    </div>
                  ))}
                </dl>
              )}
              {actions.map((c) => (
                <div key={c.key} className="flex justify-end [&_a]:min-h-9 [&_button]:min-h-9">
                  {c.render(row)}
                </div>
              ))}
            </div>
          );
        }
      : undefined);
  const [mounted, setMounted] = useState(false);
  useEffect(() => {
    setMounted(true);
  }, []);
  const globalFetching = useIsFetching();
  // Never flash "no data" while loading: an explicit isLoading always wins, and an empty table shows the
  // loader until mounted (same on server and first client render) or while any query is still fetching.
  const effectiveLoading = isLoading || (data.length === 0 && (!mounted || globalFetching > 0));
  const [search, setSearch] = useState("");
  const [activeFilters, setActiveFilters] = useState<Record<string, string>>({});
  const [sortKey, setSortKey] = useState<string | null>(null);
  const [sortDir, setSortDir] = useState<"asc" | "desc">("asc");
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set());
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(defaultPageSize);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return data.filter((row) => {
      if (q && searchMatcher && !searchMatcher(row, q)) return false;
      if (filterMatcher && !filterMatcher(row, activeFilters)) return false;
      return true;
    });
  }, [data, search, searchMatcher, activeFilters, filterMatcher]);

  const onFilteredChangeRef = useRef(onFilteredChange);
  // The expanded detail stays as wide as the visible part of a wide table
  // (sticky to its left edge) instead of as wide as all its columns.
  const scrollRef = useRef<HTMLDivElement>(null);
  const [viewportWidth, setViewportWidth] = useState(0);
  useEffect(() => {
    const el = scrollRef.current;
    if (!el || !renderExpanded) return;
    const ro = new ResizeObserver(() => setViewportWidth(el.clientWidth));
    ro.observe(el);
    setViewportWidth(el.clientWidth);
    return () => ro.disconnect();
  }, [renderExpanded]);
  onFilteredChangeRef.current = onFilteredChange;
  const prevFilteredKeyRef = useRef<string | null>(null);

  useEffect(() => {
    if (!onFilteredChangeRef.current) return;
    const key = filtered.map((r) => getRowId(r)).join("\0");
    if (prevFilteredKeyRef.current === key) return;
    prevFilteredKeyRef.current = key;
    onFilteredChangeRef.current(filtered);
  }, [filtered, getRowId]);

  const sorted = useMemo(() => {
    if (!sortKey) return filtered;
    const col = columns.find((c) => c.key === sortKey);
    if (!col?.sortValue) return filtered;
    const copy = [...filtered];
    copy.sort((a, b) => {
      const va = col.sortValue!(a);
      const vb = col.sortValue!(b);
      if (typeof va === "number" && typeof vb === "number") {
        return sortDir === "asc" ? va - vb : vb - va;
      }
      return sortDir === "asc"
        ? String(va).localeCompare(String(vb), "id")
        : String(vb).localeCompare(String(va), "id");
    });
    return copy;
  }, [filtered, sortKey, sortDir, columns]);

  const totalPages = Math.max(1, Math.ceil(sorted.length / pageSize));
  const safePage = Math.min(page, totalPages);
  const paged = useMemo(
    () => (serverPagination ? sorted : sorted.slice((safePage - 1) * pageSize, safePage * pageSize)),
    [sorted, safePage, pageSize, serverPagination],
  );

  function toggleSort(key: string) {
    if (sortKey === key) {
      setSortDir((d) => (d === "asc" ? "desc" : "asc"));
    } else {
      setSortKey(key);
      setSortDir("asc");
    }
  }

  const pageIds = paged.map(getRowId);
  const allPageSelected = pageIds.length > 0 && pageIds.every((id) => selectedIds.has(id));

  function toggleSelectAllPage() {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (allPageSelected) {
        pageIds.forEach((id) => next.delete(id));
      } else {
        pageIds.forEach((id) => next.add(id));
      }
      return next;
    });
  }

  function toggleRow(id: string) {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }

  const selectedRows = useMemo(
    () => sorted.filter((r) => selectedIds.has(getRowId(r))),
    [sorted, selectedIds, getRowId],
  );

  const hasFilterActive = search.trim() !== "" || Object.values(activeFilters).some((v) => v && v !== "ALL");

  return (
    <div className="overflow-hidden rounded-2xl border border-black/[0.06] bg-white shadow-xs">
      {/* Filter & Search Toolbar */}
      {/* Phones: search with the export button on its right, then filters / reset / extra on the next row. */}
      <div className="flex flex-col gap-2.5 border-b border-black/[0.06] px-3.5 py-3 max-sm:flex-row max-sm:flex-wrap max-sm:items-center max-sm:gap-2 max-sm:px-3 lg:flex-row lg:items-center lg:justify-between">
        <div className="flex flex-1 flex-wrap items-center gap-2.5 max-sm:contents">
          {searchMatcher && (
            <div className="relative min-w-[230px] flex-1 max-sm:order-1 max-sm:min-w-0 max-sm:basis-[calc(100%-3rem)] sm:max-w-xs">
              <Search className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2 text-black/40" />
              <input
                type="search"
                value={search}
                onChange={(e) => {
                  setSearch(e.target.value);
                  setPage(1);
                }}
                placeholder={translateUI(searchPlaceholder, locale)}
                className="h-8 w-full rounded-lg border border-transparent bg-black/[0.05] pr-3 pl-8 text-[13px] text-[#1D1D1F] placeholder:text-black/40 focus:bg-white max-sm:h-10 max-sm:rounded-xl max-sm:text-[14px]"
              />
            </div>
          )}

          {filters.map((f) => {
            const value = activeFilters[f.key] ?? "ALL";
            const on = value !== "ALL";
            const label = translateUI(f.label, locale);
            return (
              <div key={f.key} className="relative max-sm:order-3 max-sm:min-w-0 max-sm:flex-1">
                <SlidersHorizontal
                  className={cn(
                    "pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2",
                    on ? "text-[#007AFF]" : "text-black/40",
                  )}
                />
                <select
                  aria-label={label}
                  value={value}
                  onChange={(e) => {
                    setActiveFilters((prev) => ({ ...prev, [f.key]: e.target.value }));
                    setPage(1);
                  }}
                  className={cn(
                    "h-8 w-full cursor-pointer appearance-none rounded-full border pr-8 pl-8 text-[12.5px] font-semibold shadow-xs transition focus:ring-2 focus:ring-[#007AFF]/20 focus:outline-none max-sm:h-10 max-sm:text-[13px]",
                    on
                      ? "border-[#007AFF]/40 bg-[#EBF4FF] text-[#0062CC]"
                      : "border-black/[0.1] bg-white text-[#1D1D1F] hover:border-black/20 hover:bg-black/[0.02]",
                  )}
                >
                  <option value="ALL">
                    {label}: {t("Semua", "All")}
                  </option>
                  {f.options.map((opt) => (
                    <option key={opt.value} value={opt.value}>
                      {label}: {opt.label}
                    </option>
                  ))}
                </select>
                <ChevronDown
                  className={cn(
                    "pointer-events-none absolute top-1/2 right-2.5 h-3.5 w-3.5 -translate-y-1/2",
                    on ? "text-[#007AFF]" : "text-black/40",
                  )}
                />
              </div>
            );
          })}

          {hasFilterActive && (
            <button
              type="button"
              onClick={() => {
                setSearch("");
                setActiveFilters({});
                setPage(1);
              }}
              className="inline-flex h-8 items-center gap-1.5 rounded-md px-2.5 text-[12px] font-medium text-[#007AFF] hover:bg-[#007AFF]/[0.08] max-sm:order-3 max-sm:h-10"
            >
              <RotateCcw className="h-3.5 w-3.5" />
              <span>Reset</span>
            </button>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-2 max-sm:contents">
          {toolbarRight && <div className="contents max-sm:[&>*]:order-3">{toolbarRight}</div>}
          <button
            type="button"
            onClick={() => exportRowsToCSV(exportFilename, columns, sorted)}
            disabled={sorted.length === 0}
            aria-label="Export CSV"
            title="Export CSV"
            className="inline-flex h-8 items-center gap-1.5 rounded-md border border-black/[0.1] bg-white px-2.5 text-[12.5px] font-medium text-[#1D1D1F] shadow-xs transition hover:bg-black/[0.03] disabled:opacity-50 max-sm:order-2 max-sm:ml-auto max-sm:h-10 max-sm:w-10 max-sm:shrink-0 max-sm:justify-center max-sm:rounded-xl max-sm:px-0"
          >
            <Download className="h-3.5 w-3.5 text-black/55 max-sm:h-4 max-sm:w-4" />
            <span className="max-sm:hidden">Export CSV</span>
          </button>
        </div>
      </div>

      {/* Bulk Action Bar */}
      {bulkActions.length > 0 && selectedRows.length > 0 && !floatingBulkBar && (
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[#CCE4FF] bg-[#E6F2FF] px-4 py-2.5">
          <span className="text-[12.5px] font-semibold text-[#004A99]">
            {formatNumber(selectedRows.length)} {t("item dipilih", "items selected")}
          </span>
          <div className="flex flex-wrap items-center gap-2">
            {bulkActions.map((ba) => (
              <button
                key={ba.label}
                type="button"
                onClick={() => ba.onExecute(selectedRows, () => setSelectedIds(new Set()))}
                className={cn(
                  "h-8 rounded-lg px-3 text-[12px] font-semibold transition",
                  ba.tone === "danger"
                    ? "bg-[#DC2626] text-white hover:bg-[#B91C1C]"
                    : "bg-[#007AFF] text-white hover:bg-[#0062CC]",
                )}
              >
                {translateUI(ba.label, locale)}
              </button>
            ))}
            <button
              type="button"
              onClick={() => setSelectedIds(new Set())}
              className="h-8 rounded-lg px-2.5 text-[12px] font-medium text-[#475569] hover:bg-white/70"
            >
              {t("Batalkan", "Cancel")}
            </button>
          </div>
        </div>
      )}
      {/* Floating variant: one row at the bottom of the screen, actions scroll sideways. */}
      {bulkActions.length > 0 && selectedRows.length > 0 && floatingBulkBar && (
        <div
          role="toolbar"
          aria-label={t("Aksi untuk item dipilih", "Actions for selected items")}
          className="fixed bottom-[calc(84px+env(safe-area-inset-bottom))] left-1/2 z-40 flex w-max max-w-[calc(100vw-1.5rem)] -translate-x-1/2 items-center gap-2.5 rounded-2xl border border-[#CCE4FF] bg-[#E6F2FF]/95 py-2 pr-2 pl-3.5 shadow-[0_14px_40px_-10px_rgba(15,23,42,0.45)] backdrop-blur md:bottom-6 md:max-w-[calc(100vw-2rem)] lg:left-[calc(50%+130px)] lg:max-w-[calc(100vw-300px)]"
        >
          <span className="flex shrink-0 items-center gap-1.5 text-[12.5px] font-semibold whitespace-nowrap text-[#004A99]">
            <span className="rounded-full bg-[#007AFF] px-2 py-0.5 text-[12px] font-bold text-white tabular-nums">
              {formatNumber(selectedRows.length)}
            </span>
            <span className="hidden sm:inline">{t("item dipilih", "items selected")}</span>
          </span>
          <div className="flex min-w-0 flex-1 items-center justify-center-safe gap-2 overflow-x-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
            {bulkActions.map((ba) => (
              <button
                key={ba.label}
                type="button"
                onClick={() => ba.onExecute(selectedRows, () => setSelectedIds(new Set()))}
                className={cn(
                  "inline-flex h-8 shrink-0 items-center justify-center rounded-lg px-3 text-center text-[12px] font-semibold whitespace-nowrap transition",
                  ba.tone === "danger"
                    ? "bg-[#DC2626] text-white hover:bg-[#B91C1C]"
                    : "bg-[#007AFF] text-white hover:bg-[#0062CC]",
                )}
              >
                {translateUI(ba.label, locale)}
              </button>
            ))}
          </div>
          <button
            type="button"
            onClick={() => setSelectedIds(new Set())}
            aria-label={t("Batalkan pilihan", "Clear selection")}
            title={t("Batalkan pilihan", "Clear selection")}
            className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-[#475569] hover:bg-white/80"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
      )}

      {/* Loading / Error / Empty / Table States */}
      {effectiveLoading ? (
        <div className="flex flex-col items-center justify-center gap-2 py-16 text-[#64748B]">
          <LoaderCircle className="h-6 w-6 animate-spin text-[#007AFF]" />
          <p className="text-[13px] font-medium">{t("Memuat data...", "Loading data...")}</p>
        </div>
      ) : error ? (
        <div className="flex flex-col items-center justify-center gap-3 py-14 text-center">
          <TriangleAlert className="h-7 w-7 text-[#DC2626]" />
          <div>
            <p className="text-[14px] font-bold text-[#0F172A]">{t("Gagal memuat data", "Failed to load data")}</p>
            <p className="mt-0.5 text-[12.5px] text-[#64748B]">
              {t("Periksa koneksi layanan API lalu coba kembali.", "Check the API connection and try again.")}
            </p>
          </div>
          {onRetry && (
            <button
              type="button"
              onClick={onRetry}
              className="h-9 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
            >
              {t("Coba Lagi", "Try Again")}
            </button>
          )}
        </div>
      ) : sorted.length === 0 ? (
        <div className="flex flex-col items-center justify-center gap-2 py-16 text-center">
          <span className="flex h-11 w-11 items-center justify-center rounded-2xl bg-[#F1F5F9] text-[#64748B]">
            <Inbox className="h-5 w-5" />
          </span>
          <p className="mt-1 text-[14px] font-bold text-[#0F172A]">{translateUI(emptyTitle, locale)}</p>
          <p className="max-w-sm text-[12.5px] text-[#64748B]">{translateUI(emptyDescription, locale)}</p>
        </div>
      ) : (
        <>
          {mobileCard && bulkActions.length > 0 && (
            // Phones have no table header, so "select all" lives here.
            <label className="flex cursor-pointer items-center gap-2.5 border-b border-black/[0.06] bg-[#F8FAFC] px-3 py-2.5 md:hidden">
              <input
                type="checkbox"
                checked={allPageSelected}
                ref={(el) => {
                  if (el) el.indeterminate = !allPageSelected && pageIds.some((id) => selectedIds.has(id));
                }}
                onChange={toggleSelectAllPage}
                className="h-4 w-4 shrink-0 rounded border-[#CBD5E1] accent-[#007AFF]"
              />
              <span className="text-[12.5px] font-semibold text-[#1D1D1F]">
                {allPageSelected ? t("Batalkan pilih semua", "Unselect all") : t("Pilih semua", "Select all")}
                <span className="ml-1 font-normal text-[#8E8E93]">({formatNumber(pageIds.length)})</span>
              </span>
              {selectedRows.length > 0 && (
                <span className="ml-auto rounded-full bg-[#007AFF] px-2 py-0.5 text-[11px] font-bold text-white tabular-nums">
                  {t("{n} dipilih", "{n} selected", { n: formatNumber(selectedRows.length) })}
                </span>
              )}
            </label>
          )}
          {mobileCard && (
            <ul className="divide-y divide-black/[0.06] md:hidden">
              {paged.map((row) => {
                const id = getRowId(row);
                const checked = selectedIds.has(id);
                const expanded = !!renderExpanded && expandedRowId === id;
                return (
                  <li key={id} className={cn("bg-white", expanded && "bg-[#007AFF]/[0.05]", checked && "bg-[#007AFF]/[0.08]")}>
                    <div className="flex items-start gap-2.5 px-3 py-3">
                      {bulkActions.length > 0 && (
                        <input
                          type="checkbox"
                          checked={checked}
                          onChange={() => toggleRow(id)}
                          aria-label={`Pilih ${id}`}
                          className="mt-1 h-4 w-4 shrink-0 rounded border-[#CBD5E1] accent-[#007AFF]"
                        />
                      )}
                      <div
                        role={onRowClick ? "button" : undefined}
                        tabIndex={onRowClick ? 0 : undefined}
                        aria-expanded={renderExpanded ? expanded : undefined}
                        onClick={onRowClick ? () => onRowClick(row) : undefined}
                        onKeyDown={
                          onRowClick
                            ? (e) => {
                                if (e.key === "Enter" || e.key === " ") {
                                  e.preventDefault();
                                  onRowClick(row);
                                }
                              }
                            : undefined
                        }
                        className={cn("min-w-0 flex-1", onRowClick && "cursor-pointer")}
                      >
                        {mobileCard(row)}
                      </div>
                    </div>
                    {expanded && <div className="bg-[#F1F5F9] px-2 py-2">{renderExpanded(row)}</div>}
                  </li>
                );
              })}
            </ul>
          )}
          <div ref={scrollRef} className={cn(fitWidth ? "overflow-x-hidden" : "overflow-x-auto", mobileCard && "hidden md:block")}>
            <table className={cn("w-full border-collapse text-left", fitWidth ? "table-fixed" : "min-w-[780px]")}>
              <thead>
                <tr className="border-b border-black/[0.08] bg-white text-[11.5px] font-semibold text-[#6E6E73]">
                  {bulkActions.length > 0 && (
                    <th className="w-10 py-3 pr-1 pl-4">
                      <input
                        type="checkbox"
                        checked={allPageSelected}
                        onChange={toggleSelectAllPage}
                        aria-label="Pilih semua baris di halaman ini"
                        className="h-4 w-4 rounded border-[#CBD5E1] accent-[#007AFF]"
                      />
                    </th>
                  )}
                  {columns.map((col) => {
                    const sortable = !!col.sortValue;
                    const active = sortKey === col.key;
                    return (
                      <th
                        key={col.key}
                        style={col.width ? { width: col.width } : undefined}
                        className={cn(
                          "px-4 py-2",
                          col.align === "right" ? "text-right" : col.align === "center" ? "text-center" : "text-left",
                        )}
                      >
                        {sortable ? (
                          <button
                            type="button"
                            onClick={() => toggleSort(col.key)}
                            className={cn(
                              "inline-flex items-center gap-1 font-semibold hover:text-[#1D1D1F]",
                              active ? "text-[#1D1D1F]" : "text-[#6E6E73]",
                            )}
                          >
                            <span>{translateUI(col.header, locale)}</span>
                            {active ? (
                              sortDir === "asc" ? (
                                <ArrowUp className="h-3.5 w-3.5" />
                              ) : (
                                <ArrowDown className="h-3.5 w-3.5" />
                              )
                            ) : (
                              <ArrowUpDown className="h-3 w-3 opacity-45" />
                            )}
                          </button>
                        ) : (
                          translateUI(col.header, locale)
                        )}
                      </th>
                    );
                  })}
                </tr>
              </thead>
              <tbody className="text-[13px] text-[#1D1D1F]">
                {paged.map((row) => {
                  const id = getRowId(row);
                  const checked = selectedIds.has(id);
                  const expanded = !!renderExpanded && expandedRowId === id;
                  return (
                    <Fragment key={id}>
                    <tr
                      onClick={onRowClick ? () => onRowClick(row) : undefined}
                      aria-expanded={renderExpanded ? expanded : undefined}
                      className={cn(
                        // Alternating rows, as in macOS tables.
                        "transition-colors odd:bg-white even:bg-[#F5F5F7]",
                        onRowClick ? "cursor-pointer hover:!bg-[#007AFF]/[0.07]" : "hover:!bg-black/[0.03]",
                        checked && "!bg-[#007AFF]/[0.12]",
                        expanded && "!bg-[#007AFF]/[0.09] [&>td:first-child]:shadow-[inset_3px_0_0_#007AFF]",
                      )}
                    >
                      {bulkActions.length > 0 && (
                        <td className="py-3 pr-1 pl-4" onClick={(e) => e.stopPropagation()}>
                          <input
                            type="checkbox"
                            checked={checked}
                            onChange={() => toggleRow(id)}
                            aria-label={`Pilih ${id}`}
                            className="h-4 w-4 rounded border-[#CBD5E1] accent-[#007AFF]"
                          />
                        </td>
                      )}
                      {columns.map((col) => (
                        <td
                          key={col.key}
                          className={cn(
                            "px-4 py-2.5 align-middle",
                            col.align === "right"
                              ? "text-right tabular-nums"
                              : col.align === "center"
                                ? "text-center"
                                : "text-left",
                          )}
                        >
                          {col.render(row)}
                        </td>
                      ))}
                    </tr>
                    {expanded && (
                      <tr className="bg-[#F1F5F9]">
                        <td colSpan={columns.length + (bulkActions.length > 0 ? 1 : 0)} className="p-0">
                          <div
                            className="sticky left-0 px-3 py-3 sm:px-4"
                            style={viewportWidth ? { width: viewportWidth } : undefined}
                          >
                            {renderExpanded(row)}
                          </div>
                        </td>
                      </tr>
                    )}
                    </Fragment>
                  );
                })}
              </tbody>
            </table>
          </div>

          {/* Pagination Footer (shared with other lists) */}
          {serverPagination ? (
            <TablePagination
              page={serverPagination.page}
              pages={serverPagination.pages}
              total={serverPagination.total}
              pageSize={serverPagination.pageSize}
              onPage={serverPagination.onPage}
              onPageSize={serverPagination.onPageSize}
              pageSizes={serverPagination.pageSizes}
            />
          ) : (
            <TablePagination
              page={safePage}
              pages={totalPages}
              total={sorted.length}
              pageSize={pageSize}
              onPage={setPage}
              onPageSize={(n) => {
                setPageSize(n);
                setPage(1);
              }}
            />
          )}
        </>
      )}
      {/* Room under the last rows for the floating bulk bar. */}
      {floatingBulkBar && bulkActions.length > 0 && selectedRows.length > 0 && <div aria-hidden className="h-20" />}
    </div>
  );
}

export function EnterprisePreviewBanner({
  moduleName,
  productionAlternative,
}: {
  moduleName: string;
  productionAlternative?: { label: string; href: string };
}) {
  return (
    <div className="flex flex-col justify-between gap-2 rounded-xl border border-[#FDE68A] bg-[#FFFBEB] px-4 py-3 text-[12.5px] text-[#92400E] sm:flex-row sm:items-center">
      <div>
        <span className="mr-2 inline-block rounded-md bg-[#F59E0B] px-2 py-0.5 text-[10.5px] font-extrabold uppercase tracking-wide text-white">
          Preview · Segera Hadir
        </span>
        <span className="font-medium">
          Modul <b>{moduleName}</b> saat ini berjalan sebagai simulasi antarmuka (prototipe WMS bin-level). Perubahan di
          layar ini belum disimpan ke server maupun memotong saldo gudang.
        </span>
      </div>
      {productionAlternative && (
        <a
          href={productionAlternative.href}
          className="shrink-0 rounded-lg border border-[#F59E0B]/40 bg-white px-3 py-1.5 text-[12px] font-bold text-[#92400E] hover:bg-[#FEF3C7]"
        >
          {productionAlternative.label} →
        </a>
      )}
    </div>
  );
}
