"use client";

import { Moon, Sun } from "lucide-react";
import { useEffect, useState } from "react";

const STORAGE_KEY = "provio-theme";

export function ThemeToggle() {
  const [dark, setDark] = useState(false);

  useEffect(() => {
    try {
      const saved = window.localStorage.getItem(STORAGE_KEY);
      const isDark = saved === "dark";
      document.documentElement.classList.toggle("dark", isDark);
      setDark(isDark);
    } catch {
      /* ignore storage errors */
    }
  }, []);

  function toggle() {
    const next = !dark;
    setDark(next);
    document.documentElement.classList.toggle("dark", next);
    try {
      window.localStorage.setItem(STORAGE_KEY, next ? "dark" : "light");
    } catch {
      /* ignore storage errors */
    }
  }

  return (
    <button
      type="button"
      onClick={toggle}
      aria-label={dark ? "Aktifkan Light Mode" : "Aktifkan Dark Mode"}
      title={dark ? "Beralih ke Light Mode" : "Beralih ke Dark Mode"}
      className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-md border border-black/[0.08] bg-white/70 text-[#334155] shadow-xs transition hover:bg-white hover:text-[#007AFF] active:scale-95"
    >
      {dark ? <Sun className="h-4 w-4 text-amber-400" /> : <Moon className="h-4 w-4" />}
    </button>
  );
}
