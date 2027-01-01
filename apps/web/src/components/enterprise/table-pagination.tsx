"use client";

import { ChevronLeft, ChevronRight } from "lucide-react";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

/** Page numbers to show: first, last and the pages around the current one, with gaps as "…". */
function pageList(page: number, pages: number): (number | "gap")[] {
  const out: (number | "gap")[] = [];
  for (let p = 1; p <= pages; p++) {
    if (p === 1 || p === pages || Math.abs(p - page) <= 1) out.push(p);
    else if (out[out.length - 1] !== "gap") out.push("gap");
  }
  return out;
}

/**
 * Footer under every table: "31–34 of 34", rows per page and page buttons.
 * Phones get two rows (summary + rows per page, then a full-width pager); wider screens one row.
 */
export function TablePagination({
  page,
  pages,
  total,
  pageSize,
  onPage,
  onPageSize,
  pageSizes = [10, 25, 50],
  className,
}: {
  page: number;
  pages: number;
  total: number;
  pageSize: number;
  onPage: (page: number) => void;
  /** Shows the rows-per-page picker when given. */
  onPageSize?: (size: number) => void;
  pageSizes?: number[];
  className?: string;
}) {
  const { t } = useLocale();
  if (total === 0) return null;
  const from = (page - 1) * pageSize + 1;
  const to = Math.min(page * pageSize, total);
  const progress = Math.round((to / total) * 100);

  const arrow =
    "inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border border-black/[0.08] bg-white text-[#3A3A3C] shadow-xs transition hover:bg-[#F2F2F7] active:scale-95 disabled:opacity-35 disabled:shadow-none sm:h-8 sm:w-8 sm:rounded-lg";

  return (
    <div className={cn("border-t border-black/[0.06] bg-gradient-to-b from-white to-[#FAFAFC] px-3 py-2.5 sm:px-4", className)}>
      <div className="flex flex-col gap-2.5 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex items-center justify-between gap-3 sm:justify-start">
          <div className="min-w-0">
            <p className="text-[12px] text-[#6E6E73]">
              {t("Menampilkan", "Showing")}{" "}
              <strong className="font-semibold text-[#1D1D1F] tabular-nums">
                {formatNumber(from)}–{formatNumber(to)}
              </strong>{" "}
              {t("dari", "of")} <strong className="font-semibold text-[#1D1D1F] tabular-nums">{formatNumber(total)}</strong>
            </p>
            {/* How far through the list: a thin bar on phones. */}
            <div className="mt-1 h-1 w-28 overflow-hidden rounded-full bg-black/[0.06] sm:hidden" aria-hidden="true">
              <div className="h-full rounded-full bg-[#007AFF] transition-all" style={{ width: `${progress}%` }} />
            </div>
          </div>
          {onPageSize && (
            <select
              aria-label={t("Jumlah baris per halaman", "Rows per page")}
              value={pageSize}
              onChange={(e) => onPageSize(Number(e.target.value))}
              className="h-8 shrink-0 cursor-pointer rounded-full border border-black/[0.1] bg-white px-3 text-[12px] font-semibold text-[#1D1D1F] shadow-xs focus:ring-2 focus:ring-[#007AFF]/20 focus:outline-none sm:h-7 sm:rounded-md sm:px-2 sm:font-normal"
            >
              {pageSizes.map((n) => (
                <option key={n} value={n}>
                  {t("{n} / hal", "{n} / page", { n })}
                </option>
              ))}
            </select>
          )}
        </div>

        {pages > 1 && (
          <nav aria-label={t("Halaman", "Pages")} className="flex items-center justify-between gap-1.5 sm:justify-end">
            <button
              type="button"
              disabled={page <= 1}
              onClick={() => onPage(Math.max(1, page - 1))}
              aria-label={t("Halaman sebelumnya", "Previous page")}
              className={arrow}
            >
              <ChevronLeft className="h-4 w-4" />
            </button>
            <div className="flex min-w-0 flex-1 items-center justify-center gap-1 sm:flex-none">
              {pageList(page, pages).map((p, i) =>
                p === "gap" ? (
                  <span key={`gap-${i}`} className="px-0.5 text-[12px] text-[#AEAEB2]">
                    …
                  </span>
                ) : (
                  <button
                    key={p}
                    type="button"
                    onClick={() => onPage(p)}
                    aria-current={p === page ? "page" : undefined}
                    aria-label={t("Halaman {n}", "Page {n}", { n: p })}
                    className={cn(
                      "inline-flex h-9 min-w-9 items-center justify-center rounded-xl px-2 text-[13px] font-semibold tabular-nums transition active:scale-95 sm:h-8 sm:min-w-8 sm:rounded-lg sm:text-[12.5px]",
                      p === page
                        ? "bg-gradient-to-b from-[#1A8CFF] to-[#007AFF] text-white shadow-[0_4px_10px_-4px_rgba(0,122,255,0.6)]"
                        : "text-[#3A3A3C] hover:bg-[#F2F2F7]",
                    )}
                  >
                    {p}
                  </button>
                ),
              )}
            </div>
            <button
              type="button"
              disabled={page >= pages}
              onClick={() => onPage(Math.min(pages, page + 1))}
              aria-label={t("Halaman berikutnya", "Next page")}
              className={arrow}
            >
              <ChevronRight className="h-4 w-4" />
            </button>
          </nav>
        )}
      </div>
    </div>
  );
}
