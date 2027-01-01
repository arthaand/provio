// The Shopee airway bills (resi): fetched from the API and merged into one PDF
// in the browser (Shopee returns one file per shop, paper type and courier).

import { api } from "@/lib/api/client";

export type AirwayBillDocument = {
  channel_account_id: string;
  shop_name: string;
  document_type: string;
  order_sns: string[];
  pdf: string; // base64
};

export type AirwayBillsResult = {
  documents: AirwayBillDocument[];
  failed: { order_id: string; order_sn: string; reason: string }[];
  missing: number;
};

export function base64ToBytes(b64: string): Uint8Array<ArrayBuffer> {
  const bin = atob(b64);
  const out = new Uint8Array(new ArrayBuffer(bin.length));
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

/** Asks Shopee for the airway bills of these order (or booking) ids. */
export function fetchAirwayBills(ids: string[], bookings = false): Promise<AirwayBillsResult> {
  return bookings
    ? api<AirwayBillsResult>("/orders/bookings/airway-bills", { method: "POST", body: { booking_ids: ids } })
    : api<AirwayBillsResult>("/orders/airway-bills", { method: "POST", body: { order_ids: ids } });
}

/** Every document in one PDF, as a blob URL the caller revokes. */
export async function mergeAirwayBills(documents: AirwayBillDocument[]): Promise<{ url: string; pages: number; resi: number }> {
  const { PDFDocument } = await import("pdf-lib");
  const out = await PDFDocument.create();
  for (const d of documents) {
    const src = await PDFDocument.load(base64ToBytes(d.pdf), { ignoreEncryption: true });
    const pages = await out.copyPages(src, src.getPageIndices());
    pages.forEach((pg) => out.addPage(pg));
  }
  const bytes = await out.save();
  return {
    url: URL.createObjectURL(new Blob([bytes.slice().buffer], { type: "application/pdf" })),
    pages: out.getPageCount(),
    resi: documents.reduce((n, d) => n + d.order_sns.length, 0),
  };
}
