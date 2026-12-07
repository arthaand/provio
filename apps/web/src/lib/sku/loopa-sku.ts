// Canonical Loopa SKU Induk & SKU Variasi formatter for SENTRIX Web UI
// Mirrors Loopa Seller Center (useProductForm.js) & Go domain/skuformat:
//   - SKU Induk   : SKU-{CAT5}{SUFFIX}  (e.g. SKU-KEMEJ7K2QA, SUFFIX = 5..16 chars [A-Z0-9])
//   - SKU Variasi : {SKU_INDUK} (non-variant) or {SKU_INDUK}-{OPT1}-{OPT2} (variant options <= 3 chars each)

export const SKU_SUFFIX_MIN = 5;
export const SKU_SUFFIX_MAX = 16;

const GENERIC_CATEGORIES = new Set([
  "",
  "GENERAL",
  "UNCATEGORIZED",
  "MARKETPLACE",
  "SHOPEE",
  "LOOPA",
  "DEFAULT",
  "OTHER",
  "LAINNYA",
]);

function extractAlphaWords(text: string): string[] {
  return String(text || "")
    .toUpperCase()
    .trim()
    .split(/\s+/)
    .map((w) => w.replace(/[^A-Z]/g, ""))
    .filter(Boolean);
}

export function loopaCategoryCode(category: string, fallbackProductName = ""): string {
  const trimmed = String(category || "").trim();
  if (/^[A-Z]{5}$/.test(trimmed)) return trimmed;

  let words = extractAlphaWords(trimmed);
  if (words.length === 0 || (words.length === 1 && GENERIC_CATEGORIES.has(words[0]))) {
    const fb = extractAlphaWords(fallbackProductName);
    if (fb.length > 0) words = fb;
  }
  if (words.length === 0) return "PRDCT";

  let alloc: number[] = [1, 1, 1, 1, 1];
  if (words.length === 1) alloc = [5];
  else if (words.length === 2) alloc = [3, 2];
  else if (words.length === 3) alloc = [2, 2, 1];
  else if (words.length === 4) alloc = [2, 1, 1, 1];

  const used = alloc.map(() => 0);
  let code = "";
  for (let i = 0; i < alloc.length; i++) {
    const take = Math.min(alloc[i], words[i].length);
    code += words[i].slice(0, take);
    used[i] = take;
  }
  for (let i = 0; i < alloc.length && code.length < 5; i++) {
    while (code.length < 5 && used[i] < words[i].length) {
      code += words[i][used[i]];
      used[i]++;
    }
  }
  return (code + "XXXXX").slice(0, 5);
}

export function randomLoopaSuffix(length = 5): string {
  const n = Math.min(SKU_SUFFIX_MAX, Math.max(SKU_SUFFIX_MIN, length));
  const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789";
  const rand = new Uint32Array(n);
  if (typeof globalThis !== "undefined" && globalThis.crypto?.getRandomValues) {
    globalThis.crypto.getRandomValues(rand);
  } else {
    for (let i = 0; i < n; i++) rand[i] = Math.floor(Math.random() * 1_000_000);
  }
  return Array.from(rand, (r) => chars[r % chars.length]).join("");
}

export function sanitizeLoopaSuffix(value: string): string {
  return String(value || "")
    .toUpperCase()
    .replace(/[^A-Z0-9]/g, "")
    .slice(0, SKU_SUFFIX_MAX);
}

export function isValidLoopaParentSku(sku: string): boolean {
  return /^SKU-[A-Z]{5}[A-Z0-9]{5,16}$/.test(String(sku || "").trim());
}

export function buildLoopaParentSku(category: string, suffix: string, fallbackProductName = ""): string {
  const prefix = `SKU-${loopaCategoryCode(category, fallbackProductName)}`;
  const cleanSuffix = sanitizeLoopaSuffix(suffix);
  const finalSuffix = cleanSuffix.length >= SKU_SUFFIX_MIN ? cleanSuffix : randomLoopaSuffix(5);
  return `${prefix}${finalSuffix}`;
}

const DEVICE_ABBREV: Record<string, string> = {
  IPHONE: "IP",
  SAMSUNG: "SS",
  XIAOMI: "XM",
  REDMI: "RM",
  OPPO: "OP",
  VIVO: "VV",
  REALME: "RL",
  INFINIX: "IF",
  PROMAX: "PM",
  PRO: "PR",
  PLUS: "PL",
  MAX: "MX",
  MINI: "MN",
  ULTRA: "UL",
  TYPEC: "TC",
  MICROUSB: "MC",
  MICRO: "MC",
  LIGHTNING: "LN",
};

function smartOptionToken(opt: string): string {
  const normalized = String(opt || "")
    .toUpperCase()
    .replace(/PRO\s+MAX/g, "PROMAX")
    .replace(/TYPE[-\s]+C/g, "TYPEC")
    .replace(/MICRO\s+USB/g, "MICROUSB");
  const words = normalized.split(/[^A-Z0-9]+/).filter(Boolean);
  if (words.length === 0) return "";
  if (words.length === 1) {
    const w = words[0];
    if (DEVICE_ABBREV[w]) return DEVICE_ABBREV[w];
    if (/\d/.test(w) && w.length <= 5) return w;
    return w.slice(0, 3);
  }
  const hasModelOrNum = words.some((w) => DEVICE_ABBREV[w] || /\d/.test(w));
  if (hasModelOrNum) {
    let out = "";
    for (const w of words) {
      if (DEVICE_ABBREV[w]) out += DEVICE_ABBREV[w];
      else if (/^\d+$/.test(w)) out += w.slice(0, 3);
      else out += w.slice(0, 2);
      if (out.length >= 6) break;
    }
    return out.slice(0, 6);
  }
  const p1 = words[0].slice(0, 2);
  const p2 = words[1].slice(0, 2);
  return words.length >= 3 ? `${p1}${p2}${words[2].slice(0, 1)}` : `${p1}${p2}`;
}

export function buildLoopaVariantSku(parentSku: string, variation: string, forceVariant = false): string {
  const base = String(parentSku || "").trim().toUpperCase();
  const varClean = String(variation || "").trim();
  if (
    !forceVariant &&
    (!varClean || /^(default|standard|single|-)$/i.test(varClean))
  ) {
    return base;
  }

  const parts = varClean
    .split(/[,/|;·]+/)
    .map((p) => p.trim())
    .filter((p) => p && !/^(default|standard)$/i.test(p))
    .map((p) => {
      const m = /^(?:size|ukuran|uk\.?|warna|color|colour|motif|model|variasi|tipe)\s*[:#-]?\s*(.+)$/i.exec(p);
      return smartOptionToken(m ? m[1] : p);
    })
    .filter(Boolean);

  return parts.length > 0 ? `${base}-${parts.join("-")}` : base;
}
