"use client";

import { DetailDrawer } from "@/components/enterprise/enterprise-ui";
import { cn } from "@/lib/utils/format";

export type ConnectMethodOption = {
  key: string;
  icon: React.ReactNode;
  title: string;
  desc: string;
  badge: string;
  ok: boolean;
  onClick: () => void;
};

/**
 * Centered "how do you want to connect?" popup shared by the marketplace cards (Shopee, TikTok Shop, Shopify):
 * one button on the card opens it, and each option card starts one way of connecting.
 */
export function ConnectMethodChooser({
  open,
  onClose,
  title,
  subtitle,
  options,
  accent = "#007AFF",
  accentSoft = "#E6F2FF",
  children,
}: {
  open: boolean;
  onClose: () => void;
  title: string;
  subtitle: string;
  options: ConnectMethodOption[];
  accent?: string;
  accentSoft?: string;
  children?: React.ReactNode;
}) {
  return (
    <DetailDrawer centered open={open} onClose={onClose} title={title} subtitle={subtitle}>
      <div className="grid gap-3 sm:grid-cols-2">
        {options.map((o) => (
          <button
            key={o.key}
            type="button"
            onClick={o.onClick}
            style={{ ["--accent" as string]: accent, ["--accent-soft" as string]: accentSoft }}
            className="group flex flex-col items-start gap-2 rounded-2xl border border-[#E2E8F0] bg-white p-4 text-left transition hover:border-[var(--accent)] hover:bg-[#FAFCFF] hover:shadow-sm"
          >
            <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-[var(--accent-soft)] text-[var(--accent)] group-hover:bg-[var(--accent)] group-hover:text-white">
              {o.icon}
            </span>
            <span className="text-[13.5px] font-bold text-[#0F172A]">{o.title}</span>
            <span className="text-[12px] leading-relaxed text-[#64748B]">{o.desc}</span>
            <span
              className={cn(
                "mt-auto rounded-full px-2 py-0.5 text-[10.5px] font-semibold",
                o.ok ? "bg-[#ECFDF5] text-[#047857]" : "bg-[#FFFBEB] text-[#B45309]",
              )}
            >
              {o.badge}
            </span>
          </button>
        ))}
      </div>
      {children && <div className="mt-4">{children}</div>}
    </DetailDrawer>
  );
}
