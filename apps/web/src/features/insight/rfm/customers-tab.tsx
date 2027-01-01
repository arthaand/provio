"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { ArrowDown, ArrowUp, Download, Loader2, Search, Users, X } from "lucide-react";
import { useEffect, useState } from "react";
import { TablePagination } from "@/components/enterprise/table-pagination";
import { SEGMENT_ORDER, segmentLabel, type Translate } from "@/features/insight/rfm/segments";
import type { RFMCustomerPage, RFMDrill, RFMSegment } from "@/features/insight/rfm/types";
import { CARD, CONTROL, EmptyState, money, num, SegmentBadge, shortDate, Skeleton } from "@/features/insight/rfm/ui";
import { api, apiDownload } from "@/lib/api/client";
import { cn } from "@/lib/utils/format";

type SortKey = "name" | "orders" | "monetary" | "avg_order" | "last_order" | "recency";

type Props = {
  runId: string;
  drill: RFMDrill;
  setDrill: (d: RFMDrill) => void;
  onOpen: (key: string) => void;
  onError: (status: number) => string;
  t: Translate;
  locale: string;
};

export function CustomersTab({ runId, drill, setDrill, onOpen, onError, t, locale }: Props) {
  const [search, setSearch] = useState("");
  const [q, setQ] = useState("");
  const [sort, setSort] = useState<{ key: SortKey; desc: boolean }>({ key: "monetary", desc: true });
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(25);
  const [exporting, setExporting] = useState(false);
  const [exportError, setExportError] = useState("");

  // Debounce the search box.
  useEffect(() => {
    const id = window.setTimeout(() => setQ(search.trim()), 300);
    return () => window.clearTimeout(id);
  }, [search]);
  useEffect(() => setPage(1), [q, drill, runId, sort]);

  const params = {
    run_id: runId,
    segment: drill.segment || undefined,
    r: drill.r,
    f: drill.f,
    m: drill.m,
    q: q || undefined,
    sort: sort.key,
    dir: sort.desc ? "desc" : "asc",
  };
  const query = useQuery({
    queryKey: ["insight-rfm-customers", params, page, pageSize],
    queryFn: () => api<RFMCustomerPage>("/insight/rfm/customers", { query: { ...params, page, page_size: pageSize } }),
    placeholderData: keepPreviousData,
    enabled: !!runId,
  });
  const data = query.data;
  const pages = data ? Math.max(1, Math.ceil(data.total / data.page_size)) : 1;

  async function exportCsv() {
    setExporting(true);
    setExportError("");
    try {
      await apiDownload("/insight/rfm/customers/export", { ...params, lang: locale === "en" ? "en" : undefined }, "rfm-customers.csv");
    } catch (err) {
      setExportError(onError((err as { status?: number }).status ?? 0));
    } finally {
      setExporting(false);
    }
  }

  const toggleSort = (key: SortKey) =>
    setSort((s) => (s.key === key ? { key, desc: !s.desc } : { key, desc: key !== "name" }));

  const drillChips: { label: string; clear: RFMDrill }[] = [];
  if (drill.r) drillChips.push({ label: `R = ${drill.r}`, clear: { ...drill, r: undefined } });
  if (drill.f) drillChips.push({ label: `F = ${drill.f}`, clear: { ...drill, f: undefined } });
  if (drill.m) drillChips.push({ label: `M = ${drill.m}`, clear: { ...drill, m: undefined } });

  const Th = ({ k, children, right }: { k?: SortKey; children: React.ReactNode; right?: boolean }) => (
    <th className={cn("px-3 py-2.5 whitespace-nowrap", right && "text-right")}>
      {k ? (
        <button type="button" onClick={() => toggleSort(k)} className="inline-flex items-center gap-1 uppercase hover:text-[#007AFF]">
          {children}
          {sort.key === k && (sort.desc ? <ArrowDown className="h-3 w-3" /> : <ArrowUp className="h-3 w-3" />)}
        </button>
      ) : (
        children
      )}
    </th>
  );

  return (
    <div className={CARD}>
      <div className="flex flex-col gap-2 border-b border-black/[0.06] p-3 sm:flex-row sm:flex-wrap sm:items-center dark:border-white/10">
        <label className="relative min-w-0 flex-1 sm:max-w-xs">
          <Search className="pointer-events-none absolute top-1/2 left-2.5 h-4 w-4 -translate-y-1/2 text-[#8E8E93]" />
          <input
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder={t("Cari nama atau ID pelanggan", "Search name or customer ID")}
            aria-label={t("Cari pelanggan", "Search customers")}
            className={cn(CONTROL, "w-full pl-8")}
          />
        </label>
        <select
          value={drill.segment ?? ""}
          onChange={(e) => setDrill({ ...drill, segment: e.target.value as RFMSegment | "" })}
          aria-label={t("Filter segmen", "Segment filter")}
          className={cn(CONTROL, "sm:w-52")}
        >
          <option value="">{t("Semua segmen", "All segments")}</option>
          {SEGMENT_ORDER.map((s) => (
            <option key={s} value={s}>
              {segmentLabel(s, t)}
            </option>
          ))}
        </select>
        {drillChips.map((c) => (
          <button
            key={c.label}
            type="button"
            onClick={() => setDrill(c.clear)}
            className="inline-flex h-8 items-center gap-1 self-start rounded-full bg-[#007AFF]/10 px-3 text-[12px] font-semibold text-[#0062CC] sm:self-auto"
          >
            {c.label}
            <X className="h-3.5 w-3.5" />
          </button>
        ))}
        <button
          type="button"
          onClick={exportCsv}
          disabled={exporting || !data?.total}
          className="inline-flex h-9 items-center justify-center gap-1.5 rounded-lg border border-black/[0.1] bg-white px-3 text-[13px] font-medium text-[#1D1D1F] hover:bg-slate-50 disabled:opacity-50 sm:ml-auto dark:border-white/15"
        >
          {exporting ? <Loader2 className="h-4 w-4 animate-spin" /> : <Download className="h-4 w-4" />}
          {t("Ekspor CSV / Excel", "Export CSV / Excel")}
        </button>
      </div>
      {exportError && <p className="border-b border-black/[0.06] px-4 py-2 text-[12px] text-[#DC2626]">{exportError}</p>}

      {query.isError ? (
        <EmptyState
          icon={<Users className="h-5 w-5" />}
          title={t("Daftar pelanggan gagal dimuat", "Could not load customers")}
          text={onError((query.error as { status?: number }).status ?? 0)}
        />
      ) : !data ? (
        <div className="space-y-2 p-4">
          {Array.from({ length: 6 }).map((_, i) => (
            <Skeleton key={i} className="h-10" />
          ))}
        </div>
      ) : data.items.length === 0 ? (
        <EmptyState
          icon={<Users className="h-5 w-5" />}
          title={t("Tidak ada pelanggan", "No customers")}
          text={t("Tidak ada pelanggan yang cocok dengan filter ini.", "No customers match these filters.")}
        />
      ) : (
        <div className={cn("stack-table overflow-x-auto", query.isFetching && "opacity-70")}>
          <table className="w-full text-left text-[12.5px]">
            <thead className="border-b border-black/[0.06] bg-slate-50 text-[11px] text-[#8E8E93] uppercase dark:border-white/10">
              <tr>
                <Th k="name">{t("Pelanggan", "Customer")}</Th>
                <Th k="orders" right>
                  {t("Transaksi", "Orders")}
                </Th>
                <Th k="monetary" right>
                  {t("Total Nilai", "Total Value")}
                </Th>
                <Th k="avg_order" right>
                  {t("Rata-rata", "Average")}
                </Th>
                <Th k="last_order">{t("Terakhir", "Last Order")}</Th>
                <Th k="recency" right>
                  {t("Hari Sejak", "Days Since")}
                </Th>
                <Th>{t("Segmen", "Segment")}</Th>
              </tr>
            </thead>
            <tbody className="divide-y divide-black/[0.05] dark:divide-white/10">
              {data.items.map((c) => (
                <tr key={c.key} onClick={() => onOpen(c.key)} className="cursor-pointer hover:bg-[#007AFF]/[0.04]">
                  <td className="max-w-[240px] px-3 py-2.5">
                    <p className="truncate font-semibold text-[#1D1D1F]">{c.name}</p>
                    <p className="truncate font-mono text-[11px] text-[#8E8E93]">
                      {c.key}
                      {c.channel ? ` · ${c.channel}` : ""}
                    </p>
                  </td>
                  <td className="px-3 py-2.5 text-right tabular-nums">{num(c.orders, locale)}</td>
                  <td className="px-3 py-2.5 text-right font-semibold text-[#1D1D1F] tabular-nums">{money(c.monetary, locale)}</td>
                  <td className="px-3 py-2.5 text-right tabular-nums">{money(c.avg_order, locale)}</td>
                  <td className="px-3 py-2.5 whitespace-nowrap">{shortDate(c.last_order_at, locale)}</td>
                  <td className="px-3 py-2.5 text-right tabular-nums">{num(c.recency_days, locale)}</td>
                  <td className="px-3 py-2.5">
                    <SegmentBadge segment={c.segment} t={t} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {data && data.total > 0 && (
        <TablePagination
          page={page}
          pages={pages}
          total={data.total}
          pageSize={pageSize}
          onPage={setPage}
          onPageSize={(n) => {
            setPageSize(n);
            setPage(1);
          }}
        />
      )}
    </div>
  );
}
