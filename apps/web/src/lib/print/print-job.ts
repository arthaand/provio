import { errorMessage } from "@/lib/api/client";
import { showAwbLoading, type AwbLoadingText } from "./awb-loading-tab";
import { fetchAirwayBills, mergeAirwayBills, type AirwayBillsResult } from "./airway-bills";

// Hands the selected orders to the print page in a new tab. A bulk job of up
// to 200 ids is too long for a comfortable URL, so the ids go through
// localStorage under a short job key; a single order goes in the URL.

// labels / manifest: PROViO documents; awb: the marketplace airway bill (resi)
// fetched from Shopee, shown as PDFs to open and print.
export type ShippingDoc = "labels" | "manifest" | "awb";

const PREFIX = "provio:print-job:";
const KEEP_MS = 24 * 60 * 60 * 1000;

function cleanupOldJobs(now: number) {
  try {
    for (let i = localStorage.length - 1; i >= 0; i--) {
      const key = localStorage.key(i);
      if (!key?.startsWith(PREFIX)) continue;
      const created = Number(JSON.parse(localStorage.getItem(key) || "{}").created || 0);
      if (!created || now - created > KEEP_MS) localStorage.removeItem(key);
    }
  } catch {
    /* storage unavailable: nothing to clean */
  }
}

/**
 * Opens the print page for these orders in a new tab. When the browser blocks
 * the tab (pop-up blockers, browsers embedded in IDEs), the print page opens
 * in this tab instead, so printing still works; it links back to the orders.
 */
export function openShippingPrint(orderIds: string[], doc: ShippingDoc, opts: { bookings?: boolean } = {}): boolean {
  const url = shippingPrintUrl(orderIds, doc, opts);
  if (!url) return false;
  const tab = window.open(url, "_blank");
  if (tab === null) window.location.assign(url);
  return true;
}

function shippingPrintUrl(orderIds: string[], doc: ShippingDoc, opts: { bookings?: boolean } = {}): string | null {
  const ids = [...new Set(orderIds.filter(Boolean))];
  if (ids.length === 0) return null;
  const params = new URLSearchParams({ doc });
  if (doc !== "awb") params.set("autoprint", "1"); // marketplace PDFs open in their own viewer
  // Shopee bookings ("Pesanan Kilat"): the ids are booking ids, only the airway bill exists.
  if (opts.bookings) params.set("source", "bookings");
  if (ids.length === 1) {
    params.set("ids", ids[0]);
  } else {
    const now = Date.now();
    cleanupOldJobs(now);
    const job = `${now.toString(36)}${Math.random().toString(36).slice(2, 8)}`;
    try {
      localStorage.setItem(PREFIX + job, JSON.stringify({ ids, created: now }));
      params.set("job", job);
    } catch {
      params.set("ids", ids.join(",")); // storage blocked: fall back to the URL
    }
  }
  return `/orders/print?${params.toString()}`;
}

export type AirwayBillsOpenResult =
  | { status: "opened"; resi: number; failed: AirwayBillsResult["failed"]; missing: number }
  | { status: "print-page" } // popup blocked or merge failed: the print page took over
  | { status: "none"; failed: AirwayBillsResult["failed"]; missing: number }
  | { status: "error"; message: string }
  | { status: "empty" };

/**
 * Opens the Shopee airway bills straight in the browser's PDF viewer: a tab
 * opens on the click (so pop-up blockers allow it), shows a waiting screen while
 * Shopee answers, then goes to the merged PDF (a blob: URL). Without a tab, or
 * when the files cannot be merged, the print page handles the job instead.
 */
export async function openAirwayBillsPdf(
  orderIds: string[],
  opts: { bookings?: boolean; loading: AwbLoadingText },
): Promise<AirwayBillsOpenResult> {
  const ids = [...new Set(orderIds.filter(Boolean))];
  if (ids.length === 0) return { status: "empty" };
  const tab = window.open("", "_blank");
  if (tab === null) {
    openShippingPrint(ids, "awb", opts);
    return { status: "print-page" };
  }
  const loading = showAwbLoading(tab, opts.loading);

  let result: AirwayBillsResult;
  try {
    result = await fetchAirwayBills(ids, opts.bookings);
  } catch (err) {
    loading?.stop();
    tab.close();
    return { status: "error", message: errorMessage(err) };
  }
  if (result.documents.length === 0) {
    loading?.stop();
    tab.close();
    return { status: "none", failed: result.failed, missing: result.missing };
  }
  try {
    loading?.step(1);
    const merged = await mergeAirwayBills(result.documents);
    loading?.step(2);
    loading?.stop();
    // The tab reads the PDF from this page's memory: keep the URL for the
    // page's lifetime so a reload of the PDF tab still works.
    tab.location.href = merged.url;
    return { status: "opened", resi: merged.resi, failed: result.failed, missing: result.missing };
  } catch {
    loading?.stop();
    const url = shippingPrintUrl(ids, "awb", opts);
    if (url) tab.location.href = url;
    else tab.close();
    return { status: "print-page" };
  }
}

/** The order ids of a print page URL (job key or ids list). */
export function readShippingPrintIds(search: URLSearchParams): string[] {
  const direct = (search.get("ids") || "").split(",").map((s) => s.trim()).filter(Boolean);
  if (direct.length) return direct;
  const job = search.get("job");
  if (!job) return [];
  try {
    const raw = localStorage.getItem(PREFIX + job);
    const ids = raw ? (JSON.parse(raw).ids as unknown) : null;
    return Array.isArray(ids) ? ids.filter((x): x is string => typeof x === "string") : [];
  } catch {
    return [];
  }
}
