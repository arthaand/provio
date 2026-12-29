"use client";

import { useQuery, type QueryKey } from "@tanstack/react-query";
import { X } from "lucide-react";
import { createContext, useCallback, useContext, useEffect, useState } from "react";
import { cn } from "@/lib/utils/format";
import { bo, boErrorMessage, type ListResponse } from "./api";

/* ------------------------------------------------------------ status badge */

const STATUS: Record<string, { label: string; cls: string }> = {
  ACTIVE: { label: "Aktif", cls: "bg-emerald-50 text-emerald-700 ring-emerald-200" },
  TRIAL: { label: "Trial", cls: "bg-sky-50 text-sky-700 ring-sky-200" },
  EXPIRED: { label: "Kedaluwarsa", cls: "bg-orange-50 text-orange-700 ring-orange-200" },
  CANCELLED: { label: "Dibatalkan", cls: "bg-slate-100 text-slate-600 ring-slate-200" },
  SUSPENDED: { label: "Ditangguhkan", cls: "bg-red-50 text-red-700 ring-red-200" },
  CLOSED: { label: "Ditutup", cls: "bg-slate-100 text-slate-600 ring-slate-200" },
  DISABLED: { label: "Nonaktif", cls: "bg-slate-100 text-slate-600 ring-slate-200" },
  PENDING: { label: "Menunggu", cls: "bg-amber-50 text-amber-800 ring-amber-200" },
  PAID: { label: "Lunas", cls: "bg-emerald-50 text-emerald-700 ring-emerald-200" },
  FAILED: { label: "Gagal", cls: "bg-red-50 text-red-700 ring-red-200" },
  REFUNDED: { label: "Refund", cls: "bg-violet-50 text-violet-700 ring-violet-200" },
  OPEN: { label: "Terbuka", cls: "bg-blue-50 text-blue-700 ring-blue-200" },
  IN_PROGRESS: { label: "Diproses", cls: "bg-amber-50 text-amber-800 ring-amber-200" },
  RESOLVED: { label: "Selesai", cls: "bg-emerald-50 text-emerald-700 ring-emerald-200" },
  HIGH: { label: "Tinggi", cls: "bg-red-50 text-red-700 ring-red-200" },
  MEDIUM: { label: "Sedang", cls: "bg-amber-50 text-amber-800 ring-amber-200" },
  LOW: { label: "Rendah", cls: "bg-emerald-50 text-emerald-700 ring-emerald-200" },
  DRAFT: { label: "Draft", cls: "bg-slate-100 text-slate-600 ring-slate-200" },
  PUBLISHED: { label: "Terbit", cls: "bg-emerald-50 text-emerald-700 ring-emerald-200" },
  ARCHIVED: { label: "Arsip", cls: "bg-slate-100 text-slate-600 ring-slate-200" },
  MONTHLY: { label: "Bulanan", cls: "bg-slate-50 text-slate-700 ring-slate-200" },
  QUARTERLY: { label: "3 Bulan", cls: "bg-sky-50 text-sky-700 ring-sky-200" },
  SEMIANNUAL: { label: "6 Bulan", cls: "bg-violet-50 text-violet-700 ring-violet-200" },
  YEARLY: { label: "1 Tahun", cls: "bg-indigo-50 text-indigo-700 ring-indigo-200" },
  SUBSCRIPTION: { label: "Langganan", cls: "bg-blue-50 text-blue-700 ring-blue-200" },
  RENEWAL: { label: "Perpanjangan", cls: "bg-sky-50 text-sky-700 ring-sky-200" },
  UPGRADE: { label: "Ganti Paket", cls: "bg-indigo-50 text-indigo-700 ring-indigo-200" },
  TOPUP: { label: "Top-up", cls: "bg-teal-50 text-teal-700 ring-teal-200" },
  REFUND: { label: "Refund", cls: "bg-violet-50 text-violet-700 ring-violet-200" },
};

export function statusText(s: string | null | undefined): string {
  return s ? (STATUS[s]?.label ?? s) : "—";
}

export function BoStatus({ status }: { status: string | null | undefined }) {
  if (!status) return <span className="text-navy-300">—</span>;
  const s = STATUS[status] ?? { label: status, cls: "bg-slate-100 text-slate-600 ring-slate-200" };
  return (
    <span className={cn("inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-medium whitespace-nowrap ring-1 ring-inset", s.cls)}>
      {s.label}
    </span>
  );
}

/* ------------------------------------------------------------ modal */

export function Modal({
  open,
  onClose,
  title,
  description,
  children,
  footer,
  wide = false,
}: {
  open: boolean;
  onClose: () => void;
  title: string;
  description?: string;
  children: React.ReactNode;
  footer?: React.ReactNode;
  wide?: boolean;
}) {
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);
  if (!open) return null;
  return (
    <div className="fixed inset-0 z-50 flex items-end justify-center sm:items-center sm:p-4" role="dialog" aria-modal="true" aria-label={title}>
      <div className="fixed inset-0 bg-black/30" onClick={onClose} />
      <div
        className={cn(
          "relative z-10 flex max-h-[92vh] w-full flex-col overflow-hidden rounded-t-2xl border border-black/[0.08] bg-white shadow-xl sm:rounded-2xl",
          wide ? "sm:max-w-3xl" : "sm:max-w-lg",
        )}
      >
        <div className="flex items-start justify-between gap-4 border-b border-line px-5 py-4">
          <div>
            <h2 className="text-[15px] font-semibold text-navy-900">{title}</h2>
            {description && <p className="mt-0.5 text-[12.5px] text-navy-500">{description}</p>}
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Tutup"
            className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-black/[0.05] text-navy-500 hover:bg-black/[0.1]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
        <div className="flex-1 overflow-y-auto px-5 py-4">{children}</div>
        {footer && <div className="flex items-center justify-end gap-2 border-t border-line bg-surface/60 px-5 py-3">{footer}</div>}
      </div>
    </div>
  );
}

/* ------------------------------------------------------------ toast */

type Toast = { id: number; tone: "success" | "error"; message: string };
const ToastCtx = createContext<(tone: Toast["tone"], message: string) => void>(() => {});

export function ToastProvider({ children }: { children: React.ReactNode }) {
  const [items, setItems] = useState<Toast[]>([]);
  const push = useCallback((tone: Toast["tone"], message: string) => {
    const id = Date.now() + Math.random();
    setItems((xs) => [...xs, { id, tone, message }]);
    setTimeout(() => setItems((xs) => xs.filter((x) => x.id !== id)), 4200);
  }, []);
  return (
    <ToastCtx.Provider value={push}>
      {children}
      <div className="pointer-events-none fixed right-4 bottom-4 z-[60] flex w-[min(360px,calc(100vw-2rem))] flex-col gap-2" aria-live="polite">
        {items.map((t) => (
          <div
            key={t.id}
            className={cn(
              "pointer-events-auto rounded-xl border px-4 py-3 text-[13px] font-medium shadow-lg",
              t.tone === "success" ? "border-emerald-200 bg-emerald-50 text-emerald-800" : "border-red-200 bg-red-50 text-red-700",
            )}
          >
            {t.message}
          </div>
        ))}
      </div>
    </ToastCtx.Provider>
  );
}

export function useToast() {
  const push = useContext(ToastCtx);
  return {
    success: (m: string) => push("success", m),
    error: (err: unknown) => push("error", typeof err === "string" ? err : boErrorMessage(err)),
  };
}

/* ------------------------------------------------------------ data hooks */

export function useBoList<T>(key: QueryKey, path: string) {
  return useQuery({
    queryKey: ["backoffice", ...key],
    queryFn: async () => (await bo<ListResponse<T>>(path)).data,
  });
}

/* ------------------------------------------------------------ small pieces */

export function SectionCard({
  title,
  description,
  actions,
  children,
  className,
}: {
  title?: string;
  description?: string;
  actions?: React.ReactNode;
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <section className={cn("rounded-2xl border border-black/[0.06] bg-white shadow-xs", className)}>
      {(title || actions) && (
        <div className="flex flex-wrap items-start justify-between gap-3 px-5 pt-4">
          <div>
            {title && <h2 className="text-[14.5px] font-semibold text-navy-900">{title}</h2>}
            {description && <p className="mt-0.5 text-[12.5px] text-navy-500">{description}</p>}
          </div>
          {actions}
        </div>
      )}
      <div className="p-5 pt-4">{children}</div>
    </section>
  );
}

export function Checkbox({ checked, onChange, label, hint }: { checked: boolean; onChange: (v: boolean) => void; label: string; hint?: string }) {
  return (
    <label className="flex cursor-pointer items-start gap-2.5 rounded-lg border border-line px-3 py-2.5 hover:bg-surface/60">
      <input type="checkbox" className="mt-0.5 h-4 w-4 accent-[#007aff]" checked={checked} onChange={(e) => onChange(e.target.checked)} />
      <span>
        <span className="block text-[13px] font-medium text-navy-900">{label}</span>
        {hint && <span className="block text-[11.5px] text-navy-500">{hint}</span>}
      </span>
    </label>
  );
}
