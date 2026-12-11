"use client";

import { useQuery } from "@tanstack/react-query";
import { Bell, CircleCheck, Loader2 } from "lucide-react";
import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { api } from "@/lib/api/client";
import { useSession } from "@/lib/auth/session";
import { cn } from "@/lib/utils/format";

type Level = "CRITICAL" | "WARNING" | "INFO";
type Item = { id: string; level: Level; count: number; title: string; detail: string; href: string };

const LEVEL: Record<Level, { dot: string; label: string }> = {
  CRITICAL: { dot: "bg-[#DC2626]", label: "Penting" },
  WARNING: { dot: "bg-[#D97706]", label: "Perhatian" },
  INFO: { dot: "bg-[#007AFF]", label: "Menunggu" },
};

/** The bell: what needs attention now, counted by the server from live data. */
export function NotificationBell() {
  const me = useSession();
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const { data, isLoading, isError, refetch } = useQuery({
    queryKey: ["notifications"],
    queryFn: () => api<{ items: Item[]; incomplete: boolean }>("/notifications"),
    refetchInterval: 5 * 60_000,
    staleTime: 60_000,
  });
  const items = data?.items ?? [];

  // The red dot means something this person has not seen yet: a new entry, or one that grew.
  const seenKey = `provio_bell_seen:${me.merchant_id}:${me.user_id}`;
  const [seen, setSeen] = useState<Record<string, number>>({});
  useEffect(() => {
    try {
      setSeen(JSON.parse(window.localStorage.getItem(seenKey) ?? "{}") as Record<string, number>);
    } catch {
      // Without storage everything counts as new.
    }
  }, [seenKey]);
  const fresh = items.some((it) => it.count > (seen[it.id] ?? 0));

  useEffect(() => {
    if (!open || !data) return;
    const now = Object.fromEntries(data.items.map((it) => [it.id, it.count]));
    setSeen(now);
    try {
      window.localStorage.setItem(seenKey, JSON.stringify(now));
    } catch {
      // Kept for this page only.
    }
  }, [open, data, seenKey]);

  useEffect(() => {
    function onDoc(e: MouseEvent) {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    }
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape") setOpen(false);
    }
    document.addEventListener("mousedown", onDoc);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDoc);
      document.removeEventListener("keydown", onKey);
    };
  }, []);

  return (
    <div ref={ref} className="sm:relative">
      <button
        type="button"
        onClick={() => {
          if (!open) void refetch();
          setOpen((v) => !v);
        }}
        aria-label={fresh ? "Notifikasi, ada yang baru" : "Notifikasi"}
        aria-expanded={open}
        className="relative inline-flex h-9 w-9 items-center justify-center rounded-md border border-black/[0.08] bg-white/70 text-black/60 shadow-xs transition hover:bg-white sm:h-8 sm:w-8"
      >
        <Bell className="h-4 w-4" />
        {fresh && <span className="absolute top-1 right-1 h-2 w-2 rounded-full bg-[#FF3B30] ring-2 ring-white" />}
      </button>

      {open && (
        <div
          role="dialog"
          aria-label="Notifikasi"
          className="absolute inset-x-3 top-full z-40 mt-1.5 max-h-[70vh] overflow-y-auto rounded-xl border border-black/[0.1] bg-white p-1.5 shadow-xl sm:inset-x-auto sm:right-0 sm:w-[340px]"
        >
          <p className="px-2.5 pt-2 pb-1.5 text-[13px] font-bold text-[#0F172A]">Perlu perhatian</p>
          {isLoading ? (
            <p className="flex items-center gap-2 px-2.5 py-4 text-[12.5px] text-[#475569]">
              <Loader2 className="h-4 w-4 animate-spin text-[#007AFF]" /> Memuat…
            </p>
          ) : isError && !data ? (
            <div className="px-2.5 py-3 text-[12.5px] text-[#475569]">
              Notifikasi belum bisa dimuat.{" "}
              <button type="button" onClick={() => refetch()} className="font-semibold text-[#007AFF] hover:underline">
                Coba lagi
              </button>
            </div>
          ) : items.length === 0 ? (
            <p className="flex items-center gap-2 px-2.5 py-4 text-[12.5px] text-[#475569]">
              <CircleCheck className="h-4 w-4 text-[#059669]" />
              {data?.incomplete ? "Sebagian data belum bisa dimuat." : "Tidak ada yang perlu ditangani sekarang."}
            </p>
          ) : (
            <ul>
              {items.map((it) => (
                <li key={it.id}>
                  <Link
                    href={it.href}
                    onClick={() => setOpen(false)}
                    className="flex items-start gap-2.5 rounded-lg px-2.5 py-2.5 hover:bg-[#F1F5F9]"
                  >
                    <span className={cn("mt-1.5 h-2 w-2 shrink-0 rounded-full", LEVEL[it.level].dot)} aria-hidden="true" />
                    <span className="min-w-0">
                      <span className="sr-only">{LEVEL[it.level].label}: </span>
                      <span className="block text-[12.5px] leading-snug font-semibold text-[#0F172A]">{it.title}</span>
                      <span className="mt-0.5 block text-[12px] leading-snug text-[#64748B]">{it.detail}</span>
                    </span>
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </div>
  );
}
