"use client";

import { createContext, useCallback, useContext, useEffect, useState } from "react";
import { cn } from "@/lib/utils/format";

export type Locale = "id" | "en";

const STORAGE_KEY = "provio-locale";

type LocaleContextValue = {
  locale: Locale;
  setLocale: (next: Locale) => void;
  t: (idText: string, enText: string) => string;
};

const LocaleContext = createContext<LocaleContextValue>({
  locale: "id",
  setLocale: () => {},
  t: (idText) => idText,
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

  const t = useCallback((idText: string, enText: string) => (locale === "en" ? enText : idText), [locale]);

  return (
    <LocaleContext.Provider value={{ locale, setLocale, t }}>
      {children}
    </LocaleContext.Provider>
  );
}

export function useLocale() {
  return useContext(LocaleContext);
}

export function LanguageSwitcher({ className }: { className?: string }) {
  const { locale, setLocale } = useLocale();
  return (
    <div
      role="group"
      aria-label="Language switcher"
      className={cn(
        "inline-flex items-center rounded-lg border border-black/[0.1] bg-white/80 p-0.5 text-[11px] font-bold shadow-2xs backdrop-blur dark:border-slate-700 dark:bg-slate-900/80",
        className,
      )}
    >
      <button
        type="button"
        onClick={() => setLocale("id")}
        className={cn(
          "rounded-md px-2 py-1 transition",
          locale === "id"
            ? "bg-[#007AFF] text-white"
            : "text-[#64748B] hover:text-[#0F172A] dark:text-slate-400 dark:hover:text-white",
        )}
      >
        ID
      </button>
      <button
        type="button"
        onClick={() => setLocale("en")}
        className={cn(
          "rounded-md px-2 py-1 transition",
          locale === "en"
            ? "bg-[#007AFF] text-white"
            : "text-[#64748B] hover:text-[#0F172A] dark:text-slate-400 dark:hover:text-white",
        )}
      >
        EN
      </button>
    </div>
  );
}
