import { api } from "@/lib/api/client";

const PLAIN_NUMBER_RE = /^[+-]?\d+(?:[.,]\d+)?$/;

/**
 * Neutralizes CSV / Excel formula injection (OWASP A03 / SEC-09):
 * Prepends a single quote (`'`) when a string cell begins with `=`, `+`, `-`, `@`, `\t`, `\r`,
 * or leading spaces followed by a formula operator, while preserving legitimate numbers.
 */
export function sanitizeSpreadsheetFormula(value: unknown): string {
  if (value === null || value === undefined) return "";
  if (typeof value === "number") {
    return Number.isFinite(value) ? String(value) : "";
  }
  const str = String(value);
  if (!str) return "";
  if (PLAIN_NUMBER_RE.test(str.trim())) {
    return str;
  }
  const first = str[0];
  if (first === "=" || first === "+" || first === "-" || first === "@" || first === "\t" || first === "\r") {
    return `'${str}`;
  }
  const trimmedLeft = str.replace(/^ +/, "");
  if (trimmedLeft.length > 0) {
    const tf = trimmedLeft[0];
    if (tf === "=" || tf === "+" || tf === "-" || tf === "@") {
      return `'${str}`;
    }
  }
  return str;
}

/**
 * Formats a single cell safely for CSV output (both formula-sanitized and RFC 4180 quoted).
 */
export function escapeCsvCell(value: unknown, delimiter: "," | ";" = ","): string {
  const safe = sanitizeSpreadsheetFormula(value);
  if (delimiter === ";") {
    return /[";\r\n]/.test(safe) ? `"${safe.replace(/"/g, '""')}"` : safe;
  }
  return `"${safe.replace(/"/g, '""')}"`;
}

export type ServerSpreadsheetParseResult = {
  sheet_name: string;
  row_count: number;
  rows: string[][];
  csv_text: string;
};

function arrayBufferToBase64(buffer: ArrayBuffer): string {
  const bytes = new Uint8Array(buffer);
  let binary = "";
  const chunkSize = 0x8000;
  for (let i = 0; i < bytes.length; i += chunkSize) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunkSize));
  }
  return btoa(binary);
}

/**
 * Parses an `.xlsx` or `.csv` file on the Go API server via `excelize/v2` (SEC-04),
 * eliminating client-side `xlsx` supply-chain & ReDoS/Prototype Pollution exposure.
 */
export async function parseSpreadsheetOnServer(file: File): Promise<ServerSpreadsheetParseResult> {
  const buf = await file.arrayBuffer();
  return api<ServerSpreadsheetParseResult>("/spreadsheets/parse", {
    method: "POST",
    body: {
      filename: file.name,
      content_base64: arrayBufferToBase64(buf),
    },
  });
}
