"use client";

import { Globe } from "lucide-react";
import { createContext, useCallback, useContext, useEffect, useMemo, useState } from "react";
import { cn } from "@/lib/utils/format";
import { interpolate, lookupKey } from "./dictionaries";
import type { Locale, TranslationParams } from "./types";

export type { Locale, TranslationParams };

const STORAGE_KEY = "provio-locale";

type LocaleContextValue = {
  locale: Locale;
  intlLocale: "id-ID" | "en-US";
  setLocale: (next: Locale) => void;
  /** Backwards-compatible inline translator with optional {var} interpolation. */
  t: (idText: string, enText: string, params?: TranslationParams) => string;
  /** Namespaced dictionary lookup, e.g. tr("common.save") or tr("nav./purchase"). */
  tr: (key: string, params?: TranslationParams) => string;
};

const LocaleContext = createContext<LocaleContextValue>({
  locale: "id",
  intlLocale: "id-ID",
  setLocale: () => {},
  t: (idText, _enText, params) => interpolate(idText, params),
  tr: (key, params) => lookupKey(key, "id", params),
});

export function LocaleProvider({ children }: { children: React.ReactNode }) {
  const [locale, setLocaleState] = useState<Locale>("id");

  useEffect(() => {
    try {
      const saved = window.localStorage.getItem(STORAGE_KEY);
      if (saved === "id" || saved === "en") {
        setLocaleState(saved);
        document.documentElement.lang = saved;
      }
    } catch {
      // ignore storage errors
    }
  }, []);

  const setLocale = useCallback((next: Locale) => {
    setLocaleState(next);
    try {
      window.localStorage.setItem(STORAGE_KEY, next);
      document.documentElement.lang = next;
    } catch {
      // ignore storage errors
    }
  }, []);

  const value = useMemo<LocaleContextValue>(
    () => ({
      locale,
      intlLocale: locale === "en" ? "en-US" : "id-ID",
      setLocale,
      t: (idText, enText, params) => interpolate(locale === "en" ? enText : idText, params),
      tr: (key, params) => lookupKey(key, locale, params),
    }),
    [locale, setLocale],
  );

  return <LocaleContext.Provider value={value}>{children}</LocaleContext.Provider>;
}

export function useLocale() {
  return useContext(LocaleContext);
}

export function LanguageSwitcher({ className }: { className?: string }) {
  const { locale, setLocale } = useLocale();
  const options: { value: Locale; label: string; flag: string; title: string }[] = [
    { value: "id", label: "ID", flag: "🇮🇩", title: "Bahasa Indonesia" },
    { value: "en", label: "EN", flag: "🇺🇸", title: "English" },
  ];

  return (
    <div
      role="group"
      aria-label="Language switcher"
      className={cn(
        "inline-flex items-center gap-0.5 rounded-full border border-[#007AFF]/20 bg-white/90 p-0.5 text-[11px] font-semibold shadow-[0_2px_8px_rgba(0,122,255,0.12),inset_0_1px_0_rgba(255,255,255,0.95)] backdrop-blur-md",
        className,
      )}
    >
      <Globe className="ml-1.5 mr-0.5 h-3 w-3 shrink-0 text-[#007AFF]" aria-hidden="true" />
      {options.map((opt) => {
        const active = locale === opt.value;
        return (
          <button
            key={opt.value}
            type="button"
            title={opt.title}
            aria-pressed={active}
            onClick={() => setLocale(opt.value)}
            className={cn(
              "inline-flex cursor-pointer items-center gap-1 whitespace-nowrap rounded-full px-2 py-0.5 leading-none transition-all duration-200",
              active
                ? "bg-gradient-to-r from-[#007AFF] to-[#5856D6] text-white shadow-[0_2px_8px_-1px_rgba(0,122,255,0.45)]"
                : "text-[#3B82F6] hover:bg-[#007AFF]/10 hover:text-[#0051B3]",
            )}
          >
            <span className="text-[11px] leading-none" aria-hidden="true">
              {opt.flag}
            </span>
            <span className="leading-none">{opt.label}</span>
          </button>
        );
      })}
    </div>
  );
}
