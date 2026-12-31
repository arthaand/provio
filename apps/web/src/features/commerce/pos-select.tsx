"use client";

import { Check, ChevronDown, Loader2, type LucideIcon } from "lucide-react";
import { useEffect, useId, useRef, useState } from "react";
import { cn } from "@/lib/utils/format";

export type PosSelectOption = {
  value: string;
  label: string;
  description?: string;
  icon?: LucideIcon;
};

/**
 * Dropdown for the Mini POS cart panel: each option shows an icon, a label and a short description.
 * Keyboard: Enter/Space/ArrowDown opens, arrows move, Enter picks, Escape closes.
 */
export function PosSelect({
  label,
  labelIcon: LabelIcon,
  value,
  options,
  onChange,
  placeholder,
  loading = false,
  disabled = false,
  accent = "orange",
}: {
  label: string;
  labelIcon?: LucideIcon;
  value: string;
  options: PosSelectOption[];
  onChange: (value: string) => void;
  placeholder: string;
  loading?: boolean;
  disabled?: boolean;
  accent?: "orange" | "sky";
}) {
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0);
  const rootRef = useRef<HTMLDivElement>(null);
  const listId = useId();
  const selected = options.find((o) => o.value === value);
  const isDisabled = disabled || loading || options.length === 0;
  const tone =
    accent === "sky"
      ? {
          icon: "bg-[#E0F2FE] text-[#0284C7]",
          ring: "border-[#0284C7] ring-[#0284C7]/15",
          pick: "bg-[#F0F9FF]",
          check: "text-[#0284C7]",
        }
      : {
          icon: "bg-[#FFEDD5] text-[#EA580C]",
          ring: "border-[#EA580C] ring-[#EA580C]/15",
          pick: "bg-[#FFF7ED]",
          check: "text-[#EA580C]",
        };

  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (!rootRef.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, [open]);

  function openList() {
    if (isDisabled) return;
    setActive(
      Math.max(
        0,
        options.findIndex((o) => o.value === value),
      ),
    );
    setOpen(true);
  }

  function pick(v: string) {
    onChange(v);
    setOpen(false);
  }

  const SelectedIcon = selected?.icon;

  return (
    <div ref={rootRef} className="relative">
      <span className="mb-1 flex items-center gap-1.5 text-[11px] font-bold tracking-wide text-[#64748B] uppercase">
        {LabelIcon && <LabelIcon className="h-3.5 w-3.5" />}
        {label}
      </span>
      <button
        type="button"
        disabled={isDisabled}
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={listId}
        aria-busy={loading}
        onClick={() => (open ? setOpen(false) : openList())}
        onKeyDown={(e) => {
          if (!open) {
            if (["Enter", " ", "ArrowDown"].includes(e.key)) {
              e.preventDefault();
              openList();
            }
            return;
          }
          if (e.key === "Escape") {
            e.preventDefault();
            setOpen(false);
          } else if (e.key === "ArrowDown") {
            e.preventDefault();
            setActive((i) => Math.min(i + 1, options.length - 1));
          } else if (e.key === "ArrowUp") {
            e.preventDefault();
            setActive((i) => Math.max(i - 1, 0));
          } else if (e.key === "Enter" || e.key === " ") {
            e.preventDefault();
            const o = options[active];
            if (o) pick(o.value);
          } else if (e.key === "Tab") {
            setOpen(false);
          }
        }}
        className={cn(
          "flex w-full items-center gap-2.5 rounded-xl border bg-white px-2.5 py-2 text-left transition",
          open
            ? cn(tone.ring, "ring-4")
            : "border-[#DCE3EE] hover:border-[#CBD5E1] hover:shadow-sm",
          "disabled:cursor-not-allowed disabled:bg-[#F8FAFC]",
        )}
      >
        <span
          className={cn(
            "flex h-8 w-8 shrink-0 items-center justify-center rounded-lg",
            tone.icon,
          )}
        >
          {loading ? (
            <Loader2 className="h-4 w-4 animate-spin" />
          ) : SelectedIcon ? (
            <SelectedIcon className="h-4 w-4" />
          ) : LabelIcon ? (
            <LabelIcon className="h-4 w-4" />
          ) : null}
        </span>
        <span className="min-w-0 flex-1">
          <span
            className={cn(
              "block truncate text-[12.5px] font-bold",
              selected ? "text-[#0F172A]" : "text-[#94A3B8]",
            )}
          >
            {selected?.label ?? placeholder}
          </span>
          {selected?.description && (
            <span className="block truncate text-[11px] text-[#64748B]">
              {selected.description}
            </span>
          )}
        </span>
        <ChevronDown
          className={cn(
            "h-4 w-4 shrink-0 text-[#94A3B8] transition-transform",
            open && "rotate-180",
          )}
        />
      </button>

      {open && (
        <ul
          id={listId}
          role="listbox"
          aria-label={label}
          className="absolute right-0 left-0 z-50 mt-1.5 max-h-72 overflow-y-auto rounded-2xl border border-[#E2E8F0] bg-white p-1.5 shadow-xl shadow-slate-900/10"
        >
          {options.map((o, i) => {
            const Icon = o.icon;
            const isSel = o.value === value;
            return (
              <li
                key={o.value}
                role="option"
                aria-selected={isSel}
                onMouseEnter={() => setActive(i)}
                onMouseDown={(e) => {
                  e.preventDefault();
                  pick(o.value);
                }}
                className={cn(
                  "flex cursor-pointer items-center gap-2.5 rounded-xl px-2.5 py-2 transition",
                  i === active ? tone.pick : "hover:bg-[#F8FAFC]",
                )}
              >
                <span
                  className={cn(
                    "flex h-8 w-8 shrink-0 items-center justify-center rounded-lg",
                    isSel ? tone.icon : "bg-[#F1F5F9] text-[#64748B]",
                  )}
                >
                  {Icon && <Icon className="h-4 w-4" />}
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-[12.5px] font-semibold text-[#0F172A]">
                    {o.label}
                  </span>
                  {o.description && (
                    <span className="block truncate text-[11px] text-[#64748B]">
                      {o.description}
                    </span>
                  )}
                </span>
                {isSel && (
                  <Check className={cn("h-4 w-4 shrink-0", tone.check)} />
                )}
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
