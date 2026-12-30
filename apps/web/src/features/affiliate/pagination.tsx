"use client";

import { ChevronLeft, ChevronRight } from "lucide-react";
import { useEffect, useMemo, useState } from "react";

export const AFFILIATE_PAGE_SIZE = 10;

/** Client-side paging over an already loaded list (10 rows per page). */
export function usePaged<T>(items: T[], pageSize = AFFILIATE_PAGE_SIZE) {
  const [page, setPage] = useState(1);
  const pages = Math.max(1, Math.ceil(items.length / pageSize));
  // Stay in range when the list shrinks (e.g. after a reload).
  useEffect(() => {
    if (page > pages) setPage(pages);
  }, [page, pages]);
  const rows = useMemo(
    () => items.slice((page - 1) * pageSize, page * pageSize),
    [items, page, pageSize],
  );
  return { rows, page, pages, setPage, total: items.length, pageSize };
}

/** Footer under a table: "Menampilkan 1–10 dari 37" with page buttons. */
export function Pagination({
  page,
  pages,
  total,
  pageSize = AFFILIATE_PAGE_SIZE,
  onPage,
}: {
  page: number;
  pages: number;
  total: number;
  pageSize?: number;
  onPage: (p: number) => void;
}) {
  if (total === 0) return null;
  const from = (page - 1) * pageSize + 1;
  const to = Math.min(page * pageSize, total);
  // Compact page list: first, last, and the pages around the current one.
  const nums: (number | "…")[] = [];
  for (let p = 1; p <= pages; p++) {
    if (p === 1 || p === pages || Math.abs(p - page) <= 1) nums.push(p);
    else if (nums[nums.length - 1] !== "…") nums.push("…");
  }
  const btn =
    "inline-flex h-8 min-w-8 items-center justify-center rounded-lg px-2 text-[13px] font-medium transition";
  return (
    <div className="flex flex-col gap-2 border-t border-slate-200 bg-slate-50/60 px-4 py-3 sm:flex-row sm:items-center sm:justify-between">
      <p className="text-xs text-slate-500">
        Menampilkan{" "}
        <span className="font-semibold text-slate-700 tabular-nums">
          {from}–{to}
        </span>{" "}
        dari{" "}
        <span className="font-semibold text-slate-700 tabular-nums">
          {total}
        </span>
      </p>
      {pages > 1 && (
        <nav className="flex items-center gap-1" aria-label="Halaman">
          <button
            type="button"
            className={`${btn} text-slate-600 hover:bg-white disabled:opacity-40`}
            disabled={page <= 1}
            onClick={() => onPage(page - 1)}
            aria-label="Halaman sebelumnya"
          >
            <ChevronLeft className="h-4 w-4" />
          </button>
          {nums.map((n, i) =>
            n === "…" ? (
              <span key={`gap-${i}`} className="px-1 text-xs text-slate-400">
                …
              </span>
            ) : (
              <button
                key={n}
                type="button"
                aria-current={n === page ? "page" : undefined}
                onClick={() => onPage(n)}
                className={`${btn} tabular-nums ${n === page ? "bg-brand-500 text-white shadow-sm" : "text-slate-600 hover:bg-white"}`}
              >
                {n}
              </button>
            ),
          )}
          <button
            type="button"
            className={`${btn} text-slate-600 hover:bg-white disabled:opacity-40`}
            disabled={page >= pages}
            onClick={() => onPage(page + 1)}
            aria-label="Halaman berikutnya"
          >
            <ChevronRight className="h-4 w-4" />
          </button>
        </nav>
      )}
    </div>
  );
}
