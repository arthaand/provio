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
export function openShippingPrint(orderIds: string[], doc: ShippingDoc): boolean {
  const ids = [...new Set(orderIds.filter(Boolean))];
  if (ids.length === 0) return false;
  const params = new URLSearchParams({ doc });
  if (doc !== "awb") params.set("autoprint", "1"); // marketplace PDFs open in their own viewer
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
  const url = `/orders/print?${params.toString()}`;
  const tab = window.open(url, "_blank");
  if (tab === null) window.location.assign(url);
  return true;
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
