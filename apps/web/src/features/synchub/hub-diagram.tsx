"use client";

import { Layers } from "lucide-react";
import { useId } from "react";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import type { ChannelConnectionSummary } from "@/features/synchub/types";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

const empty = (code: string, name: string): ChannelConnectionSummary => ({
  channel_code: code,
  channel_name: name,
  connected: false,
  connected_count: 0,
  api_health: "DISCONNECTED",
  mapped_skus: 0,
});

const laterOf = (a?: string, b?: string) => (!a ? b : !b ? a : a > b ? a : b);

/**
 * Channels shown on the Sync Dashboard: Shopee, TikTok Shop & Tokopedia (one channel: Tokopedia connects through
 * the TikTok Shop account) and Shopify. Loopa is not shown.
 */
export function dashboardChannels(list: ChannelConnectionSummary[] | undefined): ChannelConnectionSummary[] {
  const by = new Map((list ?? []).map((c) => [c.channel_code, c]));
  const tt = by.get("TIKTOK_SHOP") ?? by.get("TIKTOK");
  const tp = by.get("TOKOPEDIA");
  const live = [tt, tp].find((c) => c?.connected) ?? tt ?? tp;
  const merged: ChannelConnectionSummary = {
    ...empty("TIKTOK_SHOP", "TikTok Shop & Tokopedia"),
    ...(live ?? {}),
    channel_code: "TIKTOK_SHOP",
    channel_name: "TikTok Shop & Tokopedia",
    connected: !!(tt?.connected || tp?.connected),
    connected_count: (tt?.connected_count ?? 0) + (tp?.connected_count ?? 0),
    mapped_skus: (tt?.mapped_skus ?? 0) + (tp?.mapped_skus ?? 0),
    last_synchronized: laterOf(tt?.last_synchronized, tp?.last_synchronized),
  };
  return [by.get("SHOPEE") ?? empty("SHOPEE", "Shopee"), merged, by.get("SHOPIFY") ?? empty("SHOPIFY", "Shopify")];
}

/**
 * Animated hub-and-spoke picture: PROViO Hub in the middle, linked to every marketplace channel by a curved line.
 * Dots flow both ways — stock goes out from the hub (blue), orders come back in (orange). Connected channels flow
 * quickly in colour; channels not connected yet show a faint, slow trickle. Motion stops for reduced-motion users.
 */
export function HubDiagram({ channels }: { channels: ChannelConnectionSummary[] }) {
  const { t } = useLocale();
  const uid = useId().replace(/:/g, "");
  const W = 360;
  const H = 210;
  // Node centres, hub in the middle. Order matches dashboardChannels(): Shopee top-left, TikTok Shop & Tokopedia
  // (the widest label) bottom-centre, Shopify top-right; extra channels go to the lower corners.
  const slots = [
    { x: 72, y: 34 },
    { x: 180, y: 182 },
    { x: 288, y: 34 },
    { x: 58, y: 160 },
    { x: 302, y: 160 },
  ];
  const hub = { x: 180, y: 94 };
  const nodes = channels.slice(0, slots.length).map((ch, i) => {
    const { x, y } = slots[i];
    // Gentle curve: control point pulled sideways from the midpoint.
    const mx = (hub.x + x) / 2;
    const my = (hub.y + y) / 2;
    const dx = x - hub.x;
    const dy = y - hub.y;
    const bend = 0.18;
    const cx = mx - dy * bend;
    const cy = my + dx * bend;
    return { ch, x, y, d: `M${hub.x},${hub.y} Q${cx},${cy} ${x},${y}`, id: `${uid}-p${i}` };
  });
  const anyConnected = nodes.some((n) => n.ch.connected);

  return (
    <div className="w-full">
      <div
        className="relative mx-auto w-full max-w-[400px] overflow-hidden rounded-2xl border border-[#DCEBFF] bg-[radial-gradient(circle_at_50%_45%,#EAF4FF_0%,#FFFFFF_62%)]"
        style={{ aspectRatio: `${W}/${H}` }}
        role="img"
        aria-label={t(
          "PROViO Hub di tengah, terhubung dua arah ke Shopee, TikTok Shop & Tokopedia, dan Shopify",
          "PROViO Hub in the middle, linked two ways to Shopee, TikTok Shop & Tokopedia and Shopify",
        )}
      >
        <svg viewBox={`0 0 ${W} ${H}`} className="absolute inset-0 h-full w-full" aria-hidden>
          <defs>
            <pattern id={`${uid}-grid`} width="16" height="16" patternUnits="userSpaceOnUse">
              <circle cx="1" cy="1" r="0.8" fill="#C7DDF7" />
            </pattern>
            <linearGradient id={`${uid}-live`} x1="0" y1="0" x2="1" y2="1">
              <stop offset="0%" stopColor="#007AFF" />
              <stop offset="100%" stopColor="#10B981" />
            </linearGradient>
            <filter id={`${uid}-glow`} x="-50%" y="-50%" width="200%" height="200%">
              <feGaussianBlur stdDeviation="2.2" result="b" />
              <feMerge>
                <feMergeNode in="b" />
                <feMergeNode in="SourceGraphic" />
              </feMerge>
            </filter>
          </defs>
          <rect width={W} height={H} fill={`url(#${uid}-grid)`} opacity="0.55" />

          {nodes.map((n) => (
            <g key={n.id}>
              {/* Track */}
              <path id={n.id} d={n.d} fill="none" stroke={n.ch.connected ? "#BFDBFE" : "#E2E8F0"} strokeWidth={6} strokeLinecap="round" />
              <path
                d={n.d}
                fill="none"
                stroke={n.ch.connected ? `url(#${uid}-live)` : "#CBD5E1"}
                strokeWidth={1.6}
                strokeLinecap="round"
                strokeDasharray={n.ch.connected ? "6 6" : "3 6"}
                className="motion-safe:animate-[hubdash_1.2s_linear_infinite]"
              />
            </g>
          ))}

          {/* Flowing data packets */}
          {nodes.map((n, i) => {
            const live = n.ch.connected;
            const dur = live ? 2.4 : 6;
            const packets = live ? [0, 0.8, 1.6] : [0];
            return (
              <g key={`${n.id}-flow`} className="motion-reduce:hidden" opacity={live ? 1 : 0.45}>
                {packets.map((delay) => (
                  <circle key={`out-${delay}`} r={live ? 3.2 : 2.4} fill="#007AFF" filter={live ? `url(#${uid}-glow)` : undefined}>
                    <animateMotion dur={`${dur}s`} begin={`${delay + i * 0.3}s`} repeatCount="indefinite" rotate="auto">
                      <mpath href={`#${n.id}`} />
                    </animateMotion>
                  </circle>
                ))}
                {packets.map((delay) => (
                  <rect
                    key={`in-${delay}`}
                    x={-3}
                    y={-3}
                    width={live ? 6 : 4.5}
                    height={live ? 6 : 4.5}
                    rx={1.5}
                    fill="#F97316"
                    filter={live ? `url(#${uid}-glow)` : undefined}
                  >
                    <animateMotion
                      dur={`${dur}s`}
                      begin={`${delay + 0.4 + i * 0.3}s`}
                      repeatCount="indefinite"
                      keyPoints="1;0"
                      keyTimes="0;1"
                      calcMode="linear"
                    >
                      <mpath href={`#${n.id}`} />
                    </animateMotion>
                  </rect>
                ))}
              </g>
            );
          })}
        </svg>

        {/* Hub with pulsing rings */}
        <div
          className="absolute -translate-x-1/2 -translate-y-1/2"
          style={{ left: `${(hub.x / W) * 100}%`, top: `${(hub.y / H) * 100}%` }}
        >
          <span className="absolute inset-0 rounded-2xl bg-[#007AFF]/30 motion-safe:animate-ping" aria-hidden />
          <span className="absolute -inset-2 rounded-[20px] bg-[#007AFF]/10 blur-sm" aria-hidden />
          <div className="relative flex items-center gap-1.5 rounded-2xl bg-gradient-to-br from-[#2F95FF] via-[#007AFF] to-[#0055D4] px-3.5 py-2.5 text-[12.5px] font-extrabold whitespace-nowrap text-white shadow-[0_8px_24px_-6px_rgba(0,122,255,0.65)] ring-1 ring-white/40">
            <Layers className="h-4 w-4" />
            PROViO Hub
            <span className="relative ml-0.5 flex h-1.5 w-1.5">
              <span className={cn("absolute h-1.5 w-1.5 rounded-full bg-[#4ADE80]", anyConnected && "motion-safe:animate-ping")} />
              <span className="relative h-1.5 w-1.5 rounded-full bg-[#4ADE80]" />
            </span>
          </div>
        </div>

        {/* Channel nodes */}
        {nodes.map(({ ch, x, y }) => (
          <div
            key={ch.channel_code}
            title={ch.connected ? t("Terhubung", "Connected") : t("Belum terhubung", "Not connected")}
            className={cn(
              "absolute flex -translate-x-1/2 -translate-y-1/2 items-center gap-1.5 rounded-xl border bg-white/95 px-2.5 py-1.5 text-[11.5px] font-bold whitespace-nowrap shadow-sm backdrop-blur",
              ch.connected ? "border-[#86EFAC] text-[#0F172A] shadow-[0_4px_14px_-6px_rgba(16,185,129,0.55)]" : "border-[#E2E8F0] text-[#64748B]",
            )}
            style={{ left: `${(x / W) * 100}%`, top: `${(y / H) * 100}%` }}
          >
            <ChannelBadge channel={ch.channel_name || ch.channel_code} className="h-5 w-5 rounded-md" />
            <span>{ch.channel_name}</span>
            <span
              className={cn(
                "rounded-full px-1.5 py-px text-[9.5px] font-semibold",
                ch.connected ? "bg-[#DCFCE7] text-[#047857]" : "bg-[#F1F5F9] text-[#94A3B8]",
              )}
            >
              {ch.connected ? t("Aktif", "Live") : t("Belum", "Off")}
            </span>
          </div>
        ))}
      </div>

      {/* Legend */}
      <div className="mt-2 flex flex-wrap items-center justify-center gap-x-4 gap-y-1 text-[11px] font-medium text-[#64748B]">
        <span className="inline-flex items-center gap-1.5">
          <span className="h-2 w-2 rounded-full bg-[#007AFF]" />
          {t("Stok dikirim ke toko", "Stock sent to shops")}
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="h-2 w-2 rounded-[2px] bg-[#F97316]" />
          {t("Pesanan masuk ke PROViO", "Orders coming into PROViO")}
        </span>
      </div>
    </div>
  );
}
