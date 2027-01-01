"use client";

import { useQuery } from "@tanstack/react-query";
import { ArrowLeft, Download, ExternalLink, Printer, RefreshCw } from "lucide-react";
import { useSearchParams } from "next/navigation";
import { Suspense, useEffect, useMemo, useRef, useState } from "react";
import { Code128Barcode } from "@/components/print/code128-barcode";
import { api, ApiError } from "@/lib/api/client";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useLocale } from "@/lib/i18n";
import { base64ToBytes, fetchAirwayBills, mergeAirwayBills } from "@/lib/print/airway-bills";
import { readShippingPrintIds, type ShippingDoc } from "@/lib/print/print-job";

type LabelItem = { sku: string; name: string; variation: string; quantity: number };

type ShippingLabel = {
  order_id: string;
  order_sn: string;
  channel: string;
  store_code: string;
  store_name: string;
  account_name: string;
  status: string;
  printable: boolean;
  carrier: string;
  package_number: string;
  cod: boolean;
  cod_amount: number;
  weight_grams: number;
  city: string;
  province: string;
  warehouse_code: string;
  order_date: string;
  ship_by?: string;
  items: LabelItem[];
  total_qty: number;
};

type Paper = "thermal" | "a4";

// Lines that fit on a 100 × 150 mm label under the header and barcodes.
const MAX_LINES_ON_LABEL = 7;

function formatWIB(raw: string | undefined, withTime = true): string {
  if (!raw) return "—";
  const d = new Date(raw);
  if (Number.isNaN(d.getTime())) return "—";
  return new Intl.DateTimeFormat("id-ID", {
    day: "2-digit",
    month: "short",
    year: "numeric",
    ...(withTime ? { hour: "2-digit", minute: "2-digit", hour12: false } : {}),
    timeZone: "Asia/Jakarta",
  }).format(d);
}

function formatWeight(grams: number): string {
  if (!grams) return "—";
  return grams >= 1000 ? `${(grams / 1000).toLocaleString("id-ID", { maximumFractionDigits: 2 })} kg` : `${grams} g`;
}

export default function ShippingPrintPage() {
  return (
    <Suspense fallback={null}>
      <ShippingPrint />
    </Suspense>
  );
}

function ShippingPrint() {
  const { tr } = useLocale();
  const search = useSearchParams();
  const initialDoc = search.get("doc");
  // Booking ids ("Pesanan Kilat") have only the marketplace airway bill.
  const bookings = search.get("source") === "bookings";
  const [doc, setDoc] = useState<ShippingDoc>(bookings ? "awb" : initialDoc === "manifest" || initialDoc === "awb" ? initialDoc : "labels");
  const [paper, setPaper] = useState<Paper>("thermal");
  // A bulk job keeps its ids in localStorage, which the server render cannot
  // read: read them after mount so server and browser render the same page.
  const [readIds, setReadIds] = useState<string[] | null>(null);
  useEffect(() => {
    setReadIds(readShippingPrintIds(new URLSearchParams(search.toString())));
  }, [search]);
  const ids = useMemo(() => readIds ?? [], [readIds]);

  const query = useQuery({
    queryKey: ["shipping-labels", ids],
    queryFn: () =>
      api<{ labels: ShippingLabel[]; missing: number }>("/orders/shipping-labels", {
        method: "POST",
        body: { order_ids: ids },
      }),
    enabled: ids.length > 0 && !bookings,
    staleTime: 60_000,
  });

  const labels = useMemo(() => query.data?.labels ?? [], [query.data]);
  const printable = useMemo(() => labels.filter((l) => l.printable), [labels]);
  const skipped = useMemo(() => labels.filter((l) => !l.printable), [labels]);

  // Opened from the orders page: show the print dialog once the documents render.
  const autoPrinted = useRef(false);
  useEffect(() => {
    if (autoPrinted.current || doc === "awb" || search.get("autoprint") !== "1" || !query.isSuccess || printable.length === 0) return;
    autoPrinted.current = true;
    const t = window.setTimeout(() => window.print(), 400);
    return () => window.clearTimeout(t);
  }, [doc, query.isSuccess, printable.length, search]);

  useEffect(() => {
    const docName = { labels: tr("shipping.docLabels"), manifest: tr("shipping.docManifest"), awb: tr("shipping.docAwb") }[doc];
    document.title = `${tr("shipping.pageTitle")} · ${docName}`;
  }, [doc, tr]);

  const pageCss =
    doc === "manifest"
      ? "@page { size: A4; margin: 12mm; }"
      : paper === "thermal"
        ? "@page { size: 100mm 150mm; margin: 0; }"
        : "@page { size: A4; margin: 5mm; }";

  return (
    <div className="min-h-screen bg-[#E2E8F0] print:bg-white">
      <style>{`
        ${pageCss}
        @media print {
          html, body { background: #fff !important; }
          .no-print { display: none !important; }
          .sheet { box-shadow: none !important; margin: 0 !important; }
          .print-break { break-after: page; page-break-after: always; }
        }
        .sheet { -webkit-print-color-adjust: exact; print-color-adjust: exact; }
      `}</style>

      <div className="no-print sticky top-0 z-10 border-b border-[#CBD5E1] bg-white/95 px-4 py-3 backdrop-blur">
        <div className="mx-auto flex max-w-5xl flex-wrap items-center gap-3">
          <a
            href="/orders"
            onClick={(e) => {
              // Opened in a new tab: close it; opened in this tab: go back to the orders.
              if (window.opener) {
                e.preventDefault();
                window.close();
              }
            }}
            className="inline-flex items-center gap-1 rounded-lg border border-[#DCE3EE] px-2.5 py-1.5 text-[12.5px] font-semibold text-[#475569] hover:bg-[#F1F5F9]"
          >
            <ArrowLeft className="h-3.5 w-3.5" />
            {tr("shipping.backToOrders")}
          </a>
          <strong className="text-[15px] text-[#0F172A]">{tr("shipping.pageTitle")}</strong>
          <div className="inline-flex rounded-xl border border-[#DCE3EE] p-0.5 text-[12.5px] font-semibold" hidden={bookings}>
            {(["labels", "manifest", "awb"] as const).map((d) => (
              <button
                key={d}
                type="button"
                onClick={() => setDoc(d)}
                className={`rounded-lg px-3 py-1.5 ${doc === d ? "bg-[#007AFF] text-white" : "text-[#475569] hover:bg-[#F1F5F9]"}`}
              >
                {d === "labels" ? tr("shipping.docLabels") : d === "manifest" ? tr("shipping.docManifest") : tr("shipping.docAwb")}
              </button>
            ))}
          </div>
          {doc === "labels" && (
            <label className="flex items-center gap-2 text-[12.5px] text-[#475569]">
              {tr("shipping.paper")}
              <select
                value={paper}
                onChange={(e) => setPaper(e.target.value as Paper)}
                className="rounded-lg border border-[#DCE3EE] bg-white px-2 py-1.5 text-[12.5px] text-[#0F172A]"
              >
                <option value="thermal">{tr("shipping.paperThermal")}</option>
                <option value="a4">{tr("shipping.paperA4")}</option>
              </select>
            </label>
          )}
          <button
            type="button"
            onClick={() => window.print()}
            disabled={printable.length === 0 || doc === "awb"}
            hidden={doc === "awb"}
            className="ml-auto inline-flex items-center gap-1.5 rounded-xl bg-[#0F172A] px-4 py-2 text-[13px] font-semibold text-white hover:bg-[#1E293B] disabled:opacity-50"
          >
            <Printer className="h-4 w-4" />
            {tr("shipping.printBtn")}
          </button>
        </div>
        <div className="mx-auto mt-2 max-w-5xl space-y-1 text-[12px]" hidden={doc === "awb"}>
          {query.isSuccess && (
            <p className="text-[#166534]">{tr("shipping.summary", { count: printable.length })}</p>
          )}
          {skipped.length > 0 && (
            <p className="text-[#92400E]">
              {tr("shipping.skipped", {
                count: skipped.length,
                list: skipped.map((l) => `${l.order_sn} (${l.status})`).join(", "),
              })}
            </p>
          )}
          {(query.data?.missing ?? 0) > 0 && (
            <p className="text-[#92400E]">{tr("shipping.missing", { count: query.data?.missing ?? 0 })}</p>
          )}
          <p className="text-[#64748B]">{tr("shipping.notAwb")}</p>
        </div>
      </div>

      <main className="mx-auto max-w-5xl px-4 py-6 print:max-w-none print:p-0">
        {ids.length > 0 && doc === "awb" ? (
          <AirwayBills ids={ids} bookings={bookings} />
        ) : readIds === null ? (
          <p className="no-print rounded-xl bg-white p-6 text-[13px] text-[#475569]">{tr("shipping.loading")}</p>
        ) : ids.length === 0 ? (
          <p className="no-print rounded-xl bg-white p-6 text-[13px] text-[#475569]">{tr("shipping.noIds")}</p>
        ) : query.isLoading ? (
          <p className="no-print rounded-xl bg-white p-6 text-[13px] text-[#475569]">{tr("shipping.loading")}</p>
        ) : query.isError ? (
          <p className="no-print rounded-xl bg-white p-6 text-[13px] text-[#B91C1C]">
            {tr("shipping.loadError")} {(query.error as Error)?.message}
          </p>
        ) : doc === "labels" ? (
          <LabelSheets labels={printable} paper={paper} />
        ) : (
          <Manifest labels={printable} />
        )}
      </main>
    </div>
  );
}

function LabelSheets({ labels, paper }: { labels: ShippingLabel[]; paper: Paper }) {
  if (paper === "thermal") {
    return (
      <div className="flex flex-col items-center gap-4 print:block">
        {labels.map((l, i) => (
          <div
            key={l.order_id}
            className={`sheet bg-white shadow-md ${i < labels.length - 1 ? "print-break" : ""}`}
            style={{ width: "100mm", height: "150mm", overflow: "hidden" }}
          >
            <PackageLabel label={l} />
          </div>
        ))}
      </div>
    );
  }
  const pages: ShippingLabel[][] = [];
  for (let i = 0; i < labels.length; i += 4) pages.push(labels.slice(i, i + 4));
  return (
    <div className="flex flex-col items-center gap-4 print:block">
      {pages.map((page, i) => (
        <div
          key={page[0].order_id}
          className={`sheet grid grid-cols-2 bg-white shadow-md ${i < pages.length - 1 ? "print-break" : ""}`}
          style={{ width: "200mm", height: "287mm", gridTemplateRows: "143.5mm 143.5mm" }}
        >
          {page.map((l) => (
            <div key={l.order_id} className="overflow-hidden border border-dashed border-[#94A3B8]">
              <PackageLabel label={l} />
            </div>
          ))}
        </div>
      ))}
    </div>
  );
}

function PackageLabel({ label: l }: { label: ShippingLabel }) {
  const { tr } = useLocale();
  const shown = l.items.slice(0, MAX_LINES_ON_LABEL);
  const more = l.items.length - shown.length;
  const destination = [l.city, l.province].filter(Boolean).join(", ") || "—";
  return (
    <div className="flex h-full flex-col p-[4mm] text-[#000]" style={{ fontSize: "9pt", lineHeight: 1.25 }}>
      <div className="flex items-start justify-between gap-[2mm] border-b-[0.6mm] border-black pb-[1.5mm]">
        <div className="min-w-0">
          <p className="truncate text-[8pt] font-semibold uppercase">
            {l.channel} · {l.store_code || "—"}
          </p>
          <p className="truncate text-[8pt]">{l.store_name || l.account_name}</p>
        </div>
        <div className="shrink-0 text-right">
          <p className="text-[7pt] uppercase">{tr("shipping.carrier")}</p>
          <p className="text-[12pt] font-black leading-tight">{l.carrier || tr("shipping.noCarrier")}</p>
        </div>
      </div>

      <div
        className={`mt-[1.5mm] rounded-[1mm] border-[0.5mm] border-black px-[2mm] py-[1mm] text-center font-black ${
          l.cod ? "bg-black text-white" : ""
        }`}
        style={{ fontSize: l.cod ? "13pt" : "10pt" }}
      >
        {l.cod ? `COD ${formatIDR(l.cod_amount)}` : tr("shipping.nonCod")}
      </div>

      <div className="mt-[2mm]">
        <p className="text-[7pt] uppercase">{l.package_number ? tr("shipping.packageNo") : tr("shipping.orderNo")}</p>
        <Code128Barcode value={l.package_number || l.order_sn} height="15mm" />
      </div>
      {l.package_number ? (
        <div className="mt-[1mm]">
          <p className="text-[7pt] uppercase">{tr("shipping.orderNo")}</p>
          <Code128Barcode value={l.order_sn} height="8mm" />
        </div>
      ) : null}

      <div className="mt-[1.5mm] grid grid-cols-2 gap-x-[2mm] gap-y-[0.5mm] border-y border-black py-[1mm] text-[8pt]">
        <p>
          <span className="font-semibold">{tr("shipping.destination")}:</span> {destination}
        </p>
        <p>
          <span className="font-semibold">{tr("shipping.shipBy")}:</span> {formatWIB(l.ship_by)}
        </p>
        <p>
          <span className="font-semibold">{tr("shipping.warehouse")}:</span> {l.warehouse_code || "—"}
        </p>
        <p>
          <span className="font-semibold">{tr("shipping.weight")}:</span> {formatWeight(l.weight_grams)}
        </p>
      </div>

      <div className="mt-[1mm] min-h-0 flex-1">
        <p className="text-[7pt] font-semibold uppercase">{tr("shipping.items")}</p>
        <table className="w-full border-collapse text-[7.5pt]">
          <tbody>
            {shown.map((it, i) => (
              <tr key={`${it.sku}-${i}`} className="border-b border-dotted border-[#555] align-top">
                <td className="py-[0.4mm] pr-[1mm]">
                  <p className="font-mono font-bold">{it.sku || "—"}</p>
                  <p className="line-clamp-1">
                    {it.name}
                    {it.variation ? ` · ${it.variation}` : ""}
                  </p>
                </td>
                <td className="w-[10mm] py-[0.4mm] text-right font-black">×{it.quantity}</td>
              </tr>
            ))}
          </tbody>
        </table>
        {more > 0 ? <p className="mt-[0.5mm] text-[7pt] italic">{tr("shipping.moreItems", { count: more })}</p> : null}
      </div>

      <div className="mt-[1mm] flex items-end justify-between border-t-[0.6mm] border-black pt-[1mm] text-[7pt]">
        <span className="font-bold">{tr("shipping.totalQty", { count: l.total_qty })}</span>
        <span>{tr("shipping.labelNotAwb")}</span>
      </div>
    </div>
  );
}

function Manifest({ labels }: { labels: ShippingLabel[] }) {
  const { tr } = useLocale();
  const printedAt = useMemo(() => formatWIB(new Date().toISOString()), []);
  const groups = useMemo(() => {
    const byCarrier = new Map<string, ShippingLabel[]>();
    for (const l of labels) {
      const key = l.carrier || tr("shipping.noCarrier");
      byCarrier.set(key, [...(byCarrier.get(key) ?? []), l]);
    }
    return [...byCarrier.entries()].sort(([a], [b]) => a.localeCompare(b, "id"));
  }, [labels, tr]);

  return (
    <div className="flex flex-col items-center gap-4 print:block">
      {groups.map(([carrier, rows], gi) => {
        const qty = rows.reduce((s, r) => s + r.total_qty, 0);
        const weight = rows.reduce((s, r) => s + (r.weight_grams || 0), 0);
        const cod = rows.reduce((s, r) => s + (r.cod ? r.cod_amount : 0), 0);
        const stores = [...new Set(rows.map((r) => r.store_name || r.store_code).filter(Boolean))].join(", ");
        const warehouses = [...new Set(rows.map((r) => r.warehouse_code).filter(Boolean))].join(", ");
        return (
          <section
            key={carrier}
            className={`sheet w-full max-w-[186mm] bg-white p-[8mm] text-[#000] shadow-md print:max-w-none print:p-0 ${
              gi < groups.length - 1 ? "print-break" : ""
            }`}
            style={{ fontSize: "9pt" }}
          >
            <header className="flex items-start justify-between border-b-2 border-black pb-[2mm]">
              <div>
                <h1 className="text-[14pt] font-black">{tr("shipping.manifestTitle")}</h1>
                <p className="mt-[0.5mm]">{tr("shipping.manifestMeta", { at: printedAt, count: rows.length })}</p>
                <p className="mt-[0.5mm]">
                  {tr("shipping.colStore")}: {stores || "—"} · {tr("shipping.warehouse")}: {warehouses || "—"}
                </p>
              </div>
              <div className="text-right">
                <p className="text-[8pt] uppercase">{tr("shipping.carrier")}</p>
                <p className="text-[16pt] font-black">{carrier}</p>
              </div>
            </header>

            <table className="mt-[3mm] w-full border-collapse text-[8.5pt]">
              <thead>
                <tr className="border-b-2 border-black text-left">
                  <th className="w-[8mm] py-[1mm]">{tr("shipping.colNo")}</th>
                  <th className="py-[1mm]">{tr("shipping.orderNo")}</th>
                  <th className="py-[1mm]">{tr("shipping.packageNo")}</th>
                  <th className="py-[1mm]">{tr("shipping.colStore")}</th>
                  <th className="py-[1mm]">{tr("shipping.destination")}</th>
                  <th className="py-[1mm] text-right">{tr("shipping.colQty")}</th>
                  <th className="py-[1mm] text-right">{tr("shipping.weight")}</th>
                  <th className="py-[1mm] text-right">{tr("shipping.colCod")}</th>
                  <th className="w-[10mm] py-[1mm] text-center">{tr("shipping.colCheck")}</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((r, i) => (
                  <tr key={r.order_id} className="border-b border-[#999]" style={{ breakInside: "avoid" }}>
                    <td className="py-[1.2mm]">{i + 1}</td>
                    <td className="py-[1.2mm] font-mono font-bold">{r.order_sn}</td>
                    <td className="py-[1.2mm] font-mono">{r.package_number || "—"}</td>
                    <td className="py-[1.2mm]">{r.store_code || "—"}</td>
                    <td className="py-[1.2mm]">{[r.city, r.province].filter(Boolean).join(", ") || "—"}</td>
                    <td className="py-[1.2mm] text-right">{r.total_qty}</td>
                    <td className="py-[1.2mm] text-right">{formatWeight(r.weight_grams)}</td>
                    <td className="py-[1.2mm] text-right">{r.cod ? formatIDR(r.cod_amount) : "—"}</td>
                    <td className="py-[1.2mm] text-center">☐</td>
                  </tr>
                ))}
              </tbody>
              <tfoot>
                <tr className="border-t-2 border-black font-bold">
                  <td colSpan={9} className="py-[1.5mm]">
                    {tr("shipping.groupTotal", {
                      count: rows.length,
                      qty,
                      weight: formatWeight(weight),
                      cod: formatIDR(cod),
                    })}
                  </td>
                </tr>
              </tfoot>
            </table>

            <div className="mt-[10mm] grid grid-cols-2 gap-[10mm]" style={{ breakInside: "avoid" }}>
              {[tr("shipping.handedBy"), tr("shipping.receivedBy")].map((who) => (
                <div key={who}>
                  <p className="font-bold">{who}</p>
                  <div className="mt-[18mm] border-t border-black pt-[1mm] text-[7.5pt]">{tr("shipping.signName")}</div>
                </div>
              ))}
            </div>
          </section>
        );
      })}
    </div>
  );
}

// The marketplace airway bills (resi). Asking Shopee creates documents there,
// so the request runs once per visit (no background refetch or retry).
function AirwayBills({ ids, bookings = false }: { ids: string[]; bookings?: boolean }) {
  const { t, tr } = useLocale();
  const query = useQuery({
    queryKey: ["airway-bills", bookings ? "bookings" : "orders", ids],
    queryFn: () => fetchAirwayBills(ids, bookings),
    retry: false,
    staleTime: Infinity,
    gcTime: Infinity,
    refetchOnWindowFocus: false,
  });

  const files = useMemo(
    () =>
      (query.data?.documents ?? []).map((d) => ({
        ...d,
        url: URL.createObjectURL(new Blob([base64ToBytes(d.pdf)], { type: "application/pdf" })),
      })),
    [query.data],
  );
  useEffect(() => () => files.forEach((f) => URL.revokeObjectURL(f.url)), [files]);

  // Every resi in one PDF (Shopee returns one file per shop, paper type and
  // courier): merged in the browser, shown in one viewer and printed at once.
  const [merged, setMerged] = useState<{ url: string; pages: number; resi: number } | null>(null);
  const [mergeError, setMergeError] = useState<string | null>(null);
  useEffect(() => {
    setMerged(null);
    setMergeError(null);
    if (files.length === 0) return;
    let alive = true;
    let url = "";
    void (async () => {
      try {
        const result = await mergeAirwayBills(files);
        if (!alive) return URL.revokeObjectURL(result.url);
        url = result.url;
        setMerged(result);
      } catch (err) {
        if (alive) setMergeError(err instanceof Error ? err.message : String(err));
      }
    })();
    return () => {
      alive = false;
      if (url) URL.revokeObjectURL(url);
    };
  }, [files]);

  // Prints a PDF shown in its frame; falls back to opening it in a tab.
  const frames = useRef<Record<string, HTMLIFrameElement | null>>({});
  const autoPrinted = useRef(false);
  const printPdf = (url: string) => {
    const win = frames.current[url]?.contentWindow;
    try {
      if (win) {
        win.focus();
        win.print();
        return;
      }
    } catch {
      /* the viewer refused: open the file instead */
    }
    window.open(url, "_blank", "noopener");
  };

  const docLabel = (t: string) =>
    t === "THERMAL_AIR_WAYBILL" ? "Thermal" : t === "NORMAL_AIR_WAYBILL" ? "A4/A6" : t.replaceAll("_", " ").toLowerCase();

  return (
    <div className="no-print space-y-4">
      <p className="rounded-xl bg-white p-4 text-[12.5px] text-[#475569]">{tr("shipping.awbNote")}</p>
      {query.isLoading ? (
        <p className="rounded-xl bg-white p-6 text-[13px] text-[#475569]">{tr("shipping.awbLoading")}</p>
      ) : query.isError ? (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[#FDE68A] bg-[#FFFBEB] p-4 text-[13px] text-[#92400E]">
          <span>
            {tr("shipping.awbDisabled")} {query.error instanceof ApiError ? query.error.message : String(query.error)}
          </span>
          <button
            type="button"
            onClick={() => void query.refetch()}
            className="inline-flex items-center gap-1.5 rounded-lg border border-[#F59E0B] bg-white px-3 py-1.5 text-[12px] font-semibold"
          >
            <RefreshCw className="h-3.5 w-3.5" />
            {tr("shipping.awbRetry")}
          </button>
        </div>
      ) : (
        <>
          {files.length === 0 ? (
            <p className="rounded-xl bg-white p-6 text-[13px] text-[#475569]">{tr("shipping.awbNone")}</p>
          ) : merged ? (
            <div className="overflow-hidden rounded-xl border border-[#DCE3EE] bg-white">
              <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
                <p className="text-[13.5px] font-bold text-[#0F172A]">
                  {t("{n} resi dalam 1 PDF", "{n} airway bills in 1 PDF", { n: merged.resi })}
                  <span className="ml-2 text-[12px] font-normal text-[#64748B]">
                    {t("{p} halaman", "{p} pages", { p: merged.pages })}
                  </span>
                </p>
                <div className="flex shrink-0 gap-2">
                  <button
                    type="button"
                    onClick={() => printPdf(merged.url)}
                    className="inline-flex items-center gap-1.5 rounded-lg bg-[#007AFF] px-3.5 py-1.5 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
                  >
                    <Printer className="h-4 w-4" />
                    {tr("shipping.printBtn")}
                  </button>
                  {/* A plain link: browsers allow it where window.open is blocked. */}
                  <a
                    href={merged.url}
                    target="_blank"
                    rel="noopener"
                    className="inline-flex items-center gap-1.5 rounded-lg bg-[#0F172A] px-3 py-1.5 text-[12px] font-semibold text-white hover:bg-[#1E293B]"
                  >
                    <ExternalLink className="h-3.5 w-3.5" />
                    {tr("shipping.awbOpen")}
                  </a>
                  <a
                    href={merged.url}
                    download={`resi-shopee-${merged.resi}.pdf`}
                    className="inline-flex items-center gap-1.5 rounded-lg border border-[#DCE3EE] px-3 py-1.5 text-[12px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC]"
                  >
                    <Download className="h-3.5 w-3.5" />
                    {tr("shipping.awbDownload")}
                  </a>
                </div>
              </div>
              {/* All resi in one viewer; the print dialog opens as soon as it loads. */}
              <iframe
                ref={(el) => {
                  frames.current[merged.url] = el;
                }}
                src={merged.url}
                title={t("{n} resi dalam 1 PDF", "{n} airway bills in 1 PDF", { n: merged.resi })}
                onLoad={() => {
                  if (!autoPrinted.current) {
                    autoPrinted.current = true;
                    printPdf(merged.url);
                  }
                }}
                className="block h-[calc(100vh-170px)] min-h-[480px] w-full border-t border-[#DCE3EE] bg-[#F1F5F9]"
              />
              <p className="border-t border-[#F1F5F9] px-4 py-2 text-[11.5px] text-[#64748B] sm:hidden">
                {t(
                  "PDF tidak tampil di HP? Ketuk Buka PDF lalu cetak dari penampil PDF.",
                  "PDF not showing on your phone? Tap Open PDF and print from the PDF viewer.",
                )}
              </p>
            </div>
          ) : mergeError ? (
            <div className="space-y-3">
              <p className="rounded-xl border border-[#FDE68A] bg-[#FFFBEB] p-3 text-[12.5px] text-[#92400E]">
                {t("Resi tidak bisa digabung jadi satu PDF ({e}); cetak per file di bawah.", "The airway bills could not be merged into one PDF ({e}); print each file below.", {
                  e: mergeError,
                })}
              </p>
              {files.map((f) => (
                <div key={f.url} className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[#DCE3EE] bg-white p-4">
                  <div className="min-w-0">
                    <p className="text-[13.5px] font-bold text-[#0F172A]">
                      {tr("shipping.awbDocTitle", { shop: f.shop_name || f.channel_account_id, type: docLabel(f.document_type), count: f.order_sns.length })}
                    </p>
                    <p className="mt-0.5 truncate font-mono text-[11px] text-[#64748B]">{f.order_sns.join(", ")}</p>
                  </div>
                  <a
                    href={f.url}
                    target="_blank"
                    rel="noopener"
                    className="inline-flex items-center gap-1.5 rounded-lg bg-[#0F172A] px-3 py-1.5 text-[12px] font-semibold text-white hover:bg-[#1E293B]"
                  >
                    <ExternalLink className="h-3.5 w-3.5" />
                    {tr("shipping.awbOpen")}
                  </a>
                </div>
              ))}
            </div>
          ) : (
            <p className="rounded-xl bg-white p-6 text-[13px] text-[#475569]">{t("Menggabungkan resi jadi satu PDF…", "Merging the airway bills into one PDF…")}</p>
          )}
          {(query.data?.failed.length ?? 0) > 0 && (
            <div className="rounded-xl border border-[#FDE68A] bg-white p-4">
              <p className="mb-2 text-[12.5px] font-semibold text-[#92400E]">
                {tr("shipping.awbFailed", { count: query.data?.failed.length ?? 0 })}
              </p>
              <table className="w-full text-[12px]">
                <tbody>
                  {query.data?.failed.map((f) => (
                    <tr key={`${f.order_id}-${f.order_sn}`} className="border-t border-[#F1F5F9] align-top">
                      <td className="py-1.5 pr-3 font-mono font-bold text-[#0F172A]">{f.order_sn}</td>
                      <td className="py-1.5 text-[#475569]">{f.reason}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          {(query.data?.missing ?? 0) > 0 && (
            <p className="text-[12px] text-[#92400E]">{tr("shipping.missing", { count: query.data?.missing ?? 0 })}</p>
          )}
        </>
      )}
    </div>
  );
}
