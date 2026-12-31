"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, RefreshCw, Search, Wand2 } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { api, ApiError, errorMessage } from "@/lib/api/client";
import { useLocale } from "@/lib/i18n";
import type { MarketplaceChannel } from "./marketplace-media";

/**
 * Marketplace categories of the product form. Each PROViO master category is
 * mapped (in the database) to a Shopee and a TikTok Shop category; the mapped
 * one is preselected per marketplace and the seller may pick another, which is
 * saved back as the mapping when the product is created.
 */

export type MarketplaceCategory = { channel_code: string; external_id: string; name: string; path: string; is_leaf: boolean };
type Suggestion = { channel_code: string; external_category_id: string; external_category_path: string; source: "SUBCATEGORY" | "CATEGORY"; is_default: boolean };
type SuggestionResponse = { items: Suggestion[]; catalog_counts: Record<string, number> };

/** The category picked for one marketplace; auto when it came from the mapping. */
export type CategoryChoice = { id: string; path: string; auto: boolean };

const CHANNEL_NAME: Record<MarketplaceChannel, string> = { SHOPEE: "Shopee", TIKTOK_SHOP: "TikTok Shop" };

/** The mapped categories of a PROViO category and the seller's current picks. */
export function useMarketplaceCategories(categoryId: string, subcategoryId: string, channels: MarketplaceChannel[]) {
  const [choices, setChoices] = useState<Partial<Record<MarketplaceChannel, CategoryChoice>>>({});
  const suggestionsQuery = useQuery({
    queryKey: ["category-mappings", categoryId, subcategoryId],
    queryFn: () => api<SuggestionResponse>("/category-mappings", { query: { category_id: categoryId, subcategory_id: subcategoryId } }),
    enabled: channels.length > 0,
    staleTime: 30_000,
  });

  // A new PROViO category (or fresh mappings) preselects the mapped category
  // of every marketplace; picks the seller made by hand stay.
  const sig = `${categoryId}|${subcategoryId}`;
  const lastSig = useRef(sig);
  useEffect(() => {
    const categoryChanged = lastSig.current !== sig;
    lastSig.current = sig;
    const items = suggestionsQuery.data?.items;
    setChoices((prev) => {
      const next: Partial<Record<MarketplaceChannel, CategoryChoice>> = {};
      for (const ch of ["SHOPEE", "TIKTOK_SHOP"] as MarketplaceChannel[]) {
        const cur = prev[ch];
        if (cur && !cur.auto && !categoryChanged) {
          next[ch] = cur;
          continue;
        }
        const s = items?.find((x) => x.channel_code === ch);
        if (s) next[ch] = { id: s.external_category_id, path: s.external_category_path, auto: true };
      }
      return next;
    });
  }, [sig, suggestionsQuery.data]);

  const missing = channels.filter((ch) => !choices[ch]);
  return {
    choices,
    setChoice: (ch: MarketplaceChannel, c: CategoryChoice) => setChoices((prev) => ({ ...prev, [ch]: c })),
    suggestions: suggestionsQuery.data?.items ?? [],
    counts: suggestionsQuery.data?.catalog_counts ?? {},
    loading: suggestionsQuery.isLoading && channels.length > 0,
    missing,
    /** "SHOPEE:100017;TIKTOK_SHOP:601226", stored on the variants. */
    encoded: channels
      .filter((ch) => choices[ch])
      .map((ch) => `${ch}:${choices[ch]!.id}`)
      .join(";"),
  };
}

/** Saves the picked categories as the mapping of the PROViO category. */
export function saveCategoryMappings(categoryId: string, items: { channel: MarketplaceChannel; id: string }[]) {
  return api("/category-mappings", {
    method: "PUT",
    body: { category_id: categoryId, items: items.map((i) => ({ channel_code: i.channel, external_category_id: i.id })) },
  });
}

export function MarketplaceCategoryPicker({
  channel,
  value,
  suggestion,
  catalogCount,
  syncAccountId,
  provioCategoryName,
  onChange,
}: {
  channel: MarketplaceChannel;
  value: CategoryChoice | undefined;
  suggestion: Suggestion | undefined;
  catalogCount: number;
  syncAccountId: string | undefined;
  provioCategoryName: string;
  onChange: (c: CategoryChoice) => void;
}) {
  const { t } = useLocale();
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState("");
  const [debounced, setDebounced] = useState("");
  useEffect(() => {
    const id = setTimeout(() => setDebounced(q.trim()), 250);
    return () => clearTimeout(id);
  }, [q]);

  const searchQuery = useQuery({
    queryKey: ["marketplace-categories", channel, debounced],
    queryFn: () => api<{ items: MarketplaceCategory[] }>("/marketplace-categories", { query: { channel, q: debounced, limit: 30 } }),
    enabled: open && catalogCount > 0,
    staleTime: 60_000,
  });

  const sync = useMutation({
    mutationFn: () => api<{ synced: number }>("/marketplace-categories/sync", { method: "POST", body: { channel_account_id: syncAccountId } }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["category-mappings"] });
      void qc.invalidateQueries({ queryKey: ["marketplace-categories", channel] });
    },
  });
  const syncError = sync.error
    ? sync.error instanceof ApiError && sync.error.code === "marketplace_integration_disabled"
      ? t("Integrasi marketplace sedang nonaktif di lingkungan ini, jadi kategori tidak bisa diambil.", "Marketplace integration is off in this environment, so categories cannot be fetched.")
      : `${t("Gagal mengambil kategori", "Fetching categories failed")}: ${errorMessage(sync.error)}`
    : null;

  const name = CHANNEL_NAME[channel];

  return (
    <div className="rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] p-3">
      <div className="mb-2 flex items-center gap-2">
        <ChannelBadge channel={name} className="h-5 w-5 shrink-0 rounded-md" />
        <span className="text-[12.5px] font-bold text-[#0F172A]">{t("Kategori {ch}", "{ch} category", { ch: name })}</span>
        <span className="text-[#DC2626]">*</span>
        {value?.auto && (
          <span className="ml-auto inline-flex items-center gap-1 rounded-full bg-[#ECFDF5] px-2 py-0.5 text-[10.5px] font-bold text-[#047857]">
            <Wand2 className="h-3 w-3" />
            {t("Otomatis dari mapping", "From the mapping")}
          </span>
        )}
        {value && !value.auto && (
          <span className="ml-auto rounded-full bg-[#EFF6FF] px-2 py-0.5 text-[10.5px] font-bold text-[#1D4ED8]">{t("Dipilih manual", "Picked by hand")}</span>
        )}
      </div>

      {catalogCount === 0 ? (
        <div className="space-y-2">
          <p className="text-[12px] text-[#92400E]">
            {t("Daftar kategori {ch} belum diambil dari marketplace.", "The {ch} category list has not been fetched from the marketplace yet.", { ch: name })}
          </p>
          <button
            type="button"
            disabled={!syncAccountId || sync.isPending}
            onClick={() => sync.mutate()}
            className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-[#BAE6FD] bg-white px-3 text-[12px] font-semibold text-[#0369A1] hover:bg-[#F0F9FF] disabled:opacity-50"
          >
            <RefreshCw className={sync.isPending ? "h-3.5 w-3.5 animate-spin" : "h-3.5 w-3.5"} />
            {sync.isPending ? t("Mengambil kategori…", "Fetching categories…") : t("Ambil kategori {ch}", "Fetch {ch} categories", { ch: name })}
          </button>
          {syncError && <p className="text-[11.5px] font-semibold text-[#B91C1C]">{syncError}</p>}
        </div>
      ) : (
        <div className="relative">
          <button
            type="button"
            onClick={() => setOpen((o) => !o)}
            aria-expanded={open}
            className={
              value
                ? "flex min-h-9 w-full items-center justify-between gap-2 rounded-lg border border-[#CBD5E1] bg-white px-3 py-1.5 text-left text-[12.5px] text-[#0F172A] hover:border-[#93C5FD]"
                : "flex min-h-9 w-full items-center justify-between gap-2 rounded-lg border border-[#FCA5A5] bg-white px-3 py-1.5 text-left text-[12.5px] text-[#94A3B8] hover:border-[#F87171]"
            }
          >
            <span className="min-w-0 flex-1 truncate">{value ? value.path : t("Pilih kategori {ch}", "Pick a {ch} category", { ch: name })}</span>
            <span className="shrink-0 text-[11px] font-semibold text-[#007AFF]">{t("Ubah", "Change")}</span>
          </button>
          {open && (
            <div className="absolute z-20 mt-1 w-full rounded-xl border border-[#E2E8F0] bg-white p-2 shadow-lg">
              <div className="relative mb-1.5">
                <Search className="absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2 text-[#94A3B8]" />
                <input
                  autoFocus
                  value={q}
                  onChange={(e) => setQ(e.target.value)}
                  placeholder={t("Cari kategori, mis. kaos", "Search categories, e.g. t-shirt")}
                  aria-label={t("Cari kategori {ch}", "Search {ch} categories", { ch: name })}
                  className="h-8 w-full rounded-lg border border-[#CBD5E1] pr-2 pl-8 text-[12.5px] focus:border-[#007AFF] focus:outline-none"
                />
              </div>
              <ul className="max-h-60 overflow-y-auto" role="listbox">
                {searchQuery.isLoading && <li className="px-2 py-1.5 text-[12px] text-[#64748B]">{t("Mencari…", "Searching…")}</li>}
                {!searchQuery.isLoading && (searchQuery.data?.items ?? []).length === 0 && (
                  <li className="px-2 py-1.5 text-[12px] text-[#64748B]">{t("Kategori tidak ditemukan.", "No category found.")}</li>
                )}
                {(searchQuery.data?.items ?? []).map((c) => (
                  <li key={c.external_id}>
                    <button
                      type="button"
                      role="option"
                      aria-selected={value?.id === c.external_id}
                      onClick={() => {
                        onChange({ id: c.external_id, path: c.path, auto: suggestion?.external_category_id === c.external_id });
                        setOpen(false);
                        setQ("");
                      }}
                      className="flex w-full items-start gap-2 rounded-lg px-2 py-1.5 text-left text-[12.5px] text-[#1E293B] hover:bg-[#F0F7FF]"
                    >
                      <Check className={value?.id === c.external_id ? "mt-0.5 h-3.5 w-3.5 shrink-0 text-[#007AFF]" : "mt-0.5 h-3.5 w-3.5 shrink-0 opacity-0"} />
                      <span>{c.path}</span>
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          )}
          <p className="mt-1 text-[11px] text-[#64748B]">
            {suggestion
              ? t("Mapping kategori PROViO \"{cat}\" → {path}", "PROViO category \"{cat}\" maps to {path}", { cat: provioCategoryName, path: suggestion.external_category_path })
              : t("Kategori PROViO \"{cat}\" belum punya mapping {ch}. Pilihan Anda akan disimpan sebagai mapping.", "PROViO category \"{cat}\" has no {ch} mapping yet. Your pick will be saved as the mapping.", { cat: provioCategoryName, ch: name })}
          </p>
        </div>
      )}
    </div>
  );
}
