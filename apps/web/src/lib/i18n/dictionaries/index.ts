import type { Locale, TranslationDict, TranslationParams } from "../types";
import { commerceDict } from "./commerce";
import { commonDict } from "./common";
import { demandDict } from "./demand";
import { domainDict } from "./domain";
import { growthDict } from "./growth";
import { insightDict } from "./insight";
import { inventoryDict } from "./inventory";
import { NAV_LABELS, SECTION_LABELS, SETTINGS_LABELS } from "./nav";
import { omnichannelDict } from "./omnichannel";
import { purchaseDict } from "./purchase";
import { shippingDict } from "./shipping";
import { syncDict } from "./sync";

export { NAV_LABELS, SECTION_LABELS, SETTINGS_LABELS };

const ALL_DICTS: Record<string, TranslationDict> = {
  common: commonDict,
  commerce: commerceDict,
  demand: demandDict,
  domain: domainDict,
  growth: growthDict,
  insight: insightDict,
  inventory: inventoryDict,
  omnichannel: omnichannelDict,
  purchase: purchaseDict,
  shipping: shippingDict,
  sync: syncDict,
  section: SECTION_LABELS,
  settings: SETTINGS_LABELS,
  nav: NAV_LABELS,
};

// Automatically build reverse lookup maps from the single source of truth above.
const ID_TO_EN = new Map<string, string>();
const EN_TO_ID = new Map<string, string>();

for (const dict of Object.values(ALL_DICTS)) {
  for (const entry of Object.values(dict)) {
    if (!ID_TO_EN.has(entry.id)) ID_TO_EN.set(entry.id, entry.en);
    if (!EN_TO_ID.has(entry.en)) EN_TO_ID.set(entry.en, entry.id);
  }
}

const ID_TO_EN_PHRASES: [RegExp, string][] = [
  [/\bSemua Gudang\b/gi, "All Warehouses"],
  [/\bSemua Store\b/gi, "All Stores"],
  [/\bSemua Status\b/gi, "All Statuses"],
  [/\bSemua Kategori\b/gi, "All Categories"],
  [/\bSemua Brand\b/gi, "All Brands"],
  [/\bBelum diisi\b/gi, "Not set"],
  [/\bBelum ada\b/gi, "No"],
  [/\bTidak ada\b/gi, "No"],
  [/\bMenunggu otorisasi\b/gi, "Awaiting authorization"],
  [/\bTerfilter\b/gi, "Filtered"],
  [/\bDari total\b/gi, "Of total"],
  [/\bitem dipilih\b/gi, "items selected"],
  [/\bhari\b/gi, "days"],
  [/\bunit\b/gi, "units"],
  [/\bpersonel operasional\b/gi, "operations staff"],
  [/\blokasi bin\b/gi, "bin locations"],
];

export function interpolate(template: string, params?: TranslationParams): string {
  if (!params) return template;
  return template.replace(/\{(\w+)\}/g, (match, key) =>
    Object.prototype.hasOwnProperty.call(params, key) ? String(params[key]) : match,
  );
}

/** Look up a namespaced key like "common.save" or "nav./purchase". */
export function lookupKey(key: string, locale: Locale, params?: TranslationParams): string {
  const dot = key.indexOf(".");
  if (dot > 0) {
    const ns = key.slice(0, dot);
    const sub = key.slice(dot + 1);
    const entry = ALL_DICTS[ns]?.[sub];
    if (entry) return interpolate(entry[locale], params);
  }
  return key;
}

/** Bidirectional UI string translator backed by the single-source domain dictionaries. */
export function translateUI(text: string | undefined, locale: Locale): string {
  if (!text) return "";
  if (locale === "id") {
    return EN_TO_ID.get(text) ?? text;
  }
  const exact = ID_TO_EN.get(text);
  if (exact) return exact;
  let out = text;
  for (const [re, rep] of ID_TO_EN_PHRASES) {
    out = out.replace(re, rep);
  }
  return out;
}
