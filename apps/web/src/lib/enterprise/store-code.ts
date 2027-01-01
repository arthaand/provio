const ALPHANUM = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ";

/**
 * Generates a deterministic 5-character uppercase alphanumeric tag representing
 * the merchant ID (FNV-1a hash), so the same merchant always shares the same
 * store code prefix (e.g. "7K2M9-001", "7K2M9-002").
 */
export function merchantCodeTag(merchantId: string): string {
  const s = (merchantId || "DEFAULT").trim();
  let hash = 0x811c9dc5;
  for (let i = 0; i < s.length; i++) {
    hash ^= s.charCodeAt(i);
    hash = Math.imul(hash, 0x01000193);
  }
  let n = hash >>> 0;
  let tag = "";
  for (let i = 0; i < 5; i++) {
    tag += ALPHANUM[n % 36];
    n = Math.floor(n / 36);
  }
  return tag;
}

/** Formats a store code as {5-char merchant tag}-{001, 002, ...}. */
export function formatStoreCode(merchantId: string, sequence: number): string {
  const seq = String(Math.max(1, sequence)).padStart(3, "0");
  return `${merchantCodeTag(merchantId)}-${seq}`;
}

/**
 * Next free store code for the merchant: highest existing {tag}-NNN number + 1,
 * so codes keep increasing after a store is deleted and never reuse a taken code.
 */
export function nextStoreCode(merchantId: string, existingCodes: readonly string[]): string {
  const prefix = `${merchantCodeTag(merchantId)}-`;
  const taken = new Set(existingCodes.map((c) => c.trim().toUpperCase()));
  let max = 0;
  for (const code of taken) {
    if (!code.startsWith(prefix)) continue;
    const n = Number.parseInt(code.slice(prefix.length), 10);
    if (/^\d+$/.test(code.slice(prefix.length)) && n > max) max = n;
  }
  let seq = max + 1;
  while (taken.has(formatStoreCode(merchantId, seq))) seq++;
  return formatStoreCode(merchantId, seq);
}
