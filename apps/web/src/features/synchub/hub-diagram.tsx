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
 * Lines draw in on mount, then packets with a short trail flow both ways — stock goes out from the hub (blue),
 * orders come back in (orange). Soft ripples spread from the hub while any channel is live. Connected channels
 * flow quickly in colour; channels not connected yet show a faint, slow trickle. Motion stops for reduced-motion users.
 */
export function HubDiagram({ channels }: { channels: ChannelConnectionSummary[] }) {
  const { t } = useLocale();
  const uid = useId().replace(/:/g, "");
  // Horizontal hub-and-spoke: the hub sits on the left, channels are stacked on the right (left-aligned chips),
  // so long names such as "TikTok Shop & Tokopedia" never collide with the hub or each other.
  const W = 440;
  const H = 200;
  const hub = { x: 92, y: H / 2 };
  const hubEdge = 152; // right edge of the hub card, where the lines start
  const nodeX = 236; // left edge of the channel chips, where the lines end
  const shown = channels.slice(0, 4);
  const rowGap = shown.length > 1 ? Math.min(66, (H - 44) / (shown.length - 1)) : 0;
  const top = H / 2 - (rowGap * (shown.length - 1)) / 2;
  const nodes = shown.map((ch, i) => {
    const x = nodeX;
    const y = top + i * rowGap;
    const mid = (hubEdge + nodeX) / 2;
    return {
      ch,
      x,
      y,
      d: `M${hubEdge},${hub.y} C${mid},${hub.y} ${mid},${y} ${nodeX},${y}`,
      id: `${uid}-p${i}`,
    };
  });
  const anyConnected = nodes.some((n) => n.ch.connected);
  // Ease-in-out along the path, so packets leave and arrive gently.
  const ease = { calcMode: "spline", keyTimes: "0;1", keySplines: "0.45 0 0.25 1" } as const;
  const trail = [
    { lag: 0, scale: 1, opacity: 1 },
    { lag: 0.07, scale: 0.72, opacity: 0.45 },
    { lag: 0.14, scale: 0.5, opacity: 0.2 },
  ];

  return (
    <div className="w-full">
      <div
        className="relative mx-auto w-full max-w-[460px] overflow-hidden rounded-2xl border border-[#DCEBFF] bg-[radial-gradient(circle_at_21%_50%,#E3F0FF_0%,#F5FAFF_40%,#FFFFFF_75%)] shadow-[inset_0_1px_0_rgba(255,255,255,0.9)]"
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
            <radialGradient id={`${uid}-fade`} cx="21%" cy="50%" r="70%">
              <stop offset="0%" stopColor="#fff" stopOpacity="1" />
              <stop offset="100%" stopColor="#fff" stopOpacity="0" />
            </radialGradient>
            <mask id={`${uid}-gridmask`}>
              <rect width={W} height={H} fill={`url(#${uid}-fade)`} />
            </mask>
            <linearGradient id={`${uid}-live`} x1="0" y1="0" x2="1" y2="1">
              <stop offset="0%" stopColor="#007AFF" />
              <stop offset="100%" stopColor="#10B981" />
            </linearGradient>
            <filter id={`${uid}-glow`} x="-100%" y="-100%" width="300%" height="300%">
              <feGaussianBlur stdDeviation="2" result="b" />
              <feMerge>
                <feMergeNode in="b" />
                <feMergeNode in="SourceGraphic" />
              </feMerge>
            </filter>
          </defs>
          <rect width={W} height={H} fill={`url(#${uid}-grid)`} opacity="0.7" mask={`url(#${uid}-gridmask)`} />

          {/* Ripples spreading from the hub */}
          <g className="motion-reduce:hidden">
            {[0, 1, 2].map((k) => (
              <circle
                key={`ripple-${k}`}
                cx={hub.x}
                cy={hub.y}
                r={26}
                fill="none"
                stroke="#007AFF"
                strokeWidth={1.2}
                opacity={0}
              >
                <animate
                  attributeName="r"
                  values="30;84"
                  dur={anyConnected ? "3.6s" : "6s"}
                  begin={`${k * (anyConnected ? 1.2 : 2)}s`}
                  repeatCount="indefinite"
                  calcMode="spline"
                  keyTimes="0;1"
                  keySplines="0.2 0.6 0.35 1"
                />
                <animate
                  attributeName="opacity"
                  values={anyConnected ? "0.35;0" : "0.15;0"}
                  dur={anyConnected ? "3.6s" : "6s"}
                  begin={`${k * (anyConnected ? 1.2 : 2)}s`}
                  repeatCount="indefinite"
                />
              </circle>
            ))}
          </g>

          {/* Slowly turning orbit around the hub */}
          <circle
            cx={hub.x}
            cy={hub.y}
            r={70}
            fill="none"
            stroke="#93C5FD"
            strokeWidth={1}
            strokeDasharray="2 6"
            strokeLinecap="round"
            opacity={0.8}
          >
            <animateTransform
              attributeName="transform"
              type="rotate"
              from={`0 ${hub.x} ${hub.y}`}
              to={`360 ${hub.x} ${hub.y}`}
              dur="24s"
              repeatCount="indefinite"
            />
          </circle>

          {nodes.map((n, i) => (
            <g key={n.id}>
              {/* Track, drawn in on mount */}
              <path
                id={n.id}
                d={n.d}
                pathLength={1}
                fill="none"
                stroke={n.ch.connected ? "#BFDBFE" : "#E2E8F0"}
                strokeWidth={7}
                strokeLinecap="round"
                strokeDasharray={1}
                className="motion-safe:animate-[hubdraw_0.9s_ease-out_both]"
                style={{ animationDelay: `${i * 0.12}s` }}
              />
              <path
                d={n.d}
                fill="none"
                stroke={n.ch.connected ? `url(#${uid}-live)` : "#CBD5E1"}
                strokeWidth={1.6}
                strokeLinecap="round"
                strokeDasharray={n.ch.connected ? "6 6" : "3 7"}
                className={n.ch.connected ? "motion-safe:animate-[hubdash_1.2s_linear_infinite]" : "motion-safe:animate-[hubdash_3s_linear_infinite]"}
              />
            </g>
          ))}

          {/* Flowing data packets with a short trail */}
          {nodes.map((n, i) => {
            const live = n.ch.connected;
            const dur = live ? 2.4 : 6;
            const packets = live ? [0, 1.2] : [0];
            const glow = live ? `url(#${uid}-glow)` : undefined;
            return (
              <g key={`${n.id}-flow`} className="motion-reduce:hidden" opacity={live ? 1 : 0.4}>
                {packets.flatMap((delay) =>
                  trail.map((tr) => (
                    <circle
                      key={`out-${delay}-${tr.lag}`}
                      r={(live ? 3.4 : 2.4) * tr.scale}
                      fill="#007AFF"
                      opacity={tr.opacity}
                      filter={tr.lag === 0 ? glow : undefined}
                    >
                      <animateMotion
                        dur={`${dur}s`}
                        begin={`${delay + i * 0.35 + tr.lag + 0.9}s`}
                        repeatCount="indefinite"
                        keyPoints="0;1"
                        {...ease}
                      >
                        <mpath href={`#${n.id}`} />
                      </animateMotion>
                    </circle>
                  )),
                )}
                {packets.flatMap((delay) =>
                  trail.map((tr) => {
                    const size = (live ? 6.2 : 4.5) * tr.scale;
                    return (
                      <rect
                        key={`in-${delay}-${tr.lag}`}
                        x={-size / 2}
                        y={-size / 2}
                        width={size}
                        height={size}
                        rx={size / 4}
                        fill="#F97316"
                        opacity={tr.opacity}
                        filter={tr.lag === 0 ? glow : undefined}
                      >
                        <animateMotion
                          dur={`${dur}s`}
                          begin={`${delay + 0.6 + i * 0.35 + tr.lag + 0.9}s`}
                          repeatCount="indefinite"
                          keyPoints="1;0"
                          {...ease}
                        >
                          <mpath href={`#${n.id}`} />
                        </animateMotion>
                      </rect>
                    );
                  }),
                )}
              </g>
            );
          })}
        </svg>

        {/* Hub */}
        <div
          className="absolute -translate-x-1/2 -translate-y-1/2"
          style={{ left: `${(hub.x / W) * 100}%`, top: `${(hub.y / H) * 100}%` }}
        >
          <span className="absolute -inset-2 rounded-[20px] bg-[#007AFF]/15 blur-md" aria-hidden />
          <div className="relative flex items-center gap-1.5 overflow-hidden rounded-2xl bg-gradient-to-br from-[#3B9BFF] via-[#007AFF] to-[#0052CC] px-3.5 py-2.5 text-[12.5px] font-extrabold whitespace-nowrap text-white shadow-[0_10px_28px_-8px_rgba(0,122,255,0.7)] ring-1 ring-white/40">
            <span
              className="pointer-events-none absolute inset-y-0 -left-1/2 w-1/2 -skew-x-12 bg-gradient-to-r from-transparent via-white/35 to-transparent motion-safe:animate-[hubshine_3.5s_ease-in-out_infinite]"
              aria-hidden
            />
            <Layers className="relative h-4 w-4" />
            <span className="relative">PROViO Hub</span>
            <span className="relative ml-0.5 flex h-1.5 w-1.5">
              <span className={cn("absolute h-1.5 w-1.5 rounded-full bg-[#4ADE80]", anyConnected && "motion-safe:animate-ping")} />
              <span className="relative h-1.5 w-1.5 rounded-full bg-[#4ADE80]" />
            </span>
          </div>
        </div>

        {/* Channel nodes */}
        {nodes.map(({ ch, x, y }, i) => (
          <div
            key={ch.channel_code}
            title={ch.connected ? t("Terhubung", "Connected") : t("Belum terhubung", "Not connected")}
            className="absolute max-w-[46%] -translate-y-1/2"
            style={{ left: `${(x / W) * 100}%`, top: `${(y / H) * 100}%` }}
          >
            <div
              className={cn(
                "flex min-w-0 items-center gap-2 rounded-xl border bg-white/95 py-1.5 pr-3 pl-1.5 backdrop-blur motion-safe:animate-[hubpop_0.5s_cubic-bezier(0.34,1.56,0.64,1)_both]",
                ch.connected
                  ? "border-[#A7F3D0] shadow-[0_6px_18px_-8px_rgba(16,185,129,0.6)]"
                  : "border-dashed border-[#CBD5E1] shadow-sm",
              )}
              style={{ animationDelay: `${0.35 + i * 0.12}s` }}
            >
              <span className="relative shrink-0">
                <ChannelBadge
                  channel={ch.channel_name || ch.channel_code}
                  className={cn("h-6 w-6 rounded-lg", !ch.connected && "opacity-60 grayscale")}
                />
              </span>
              <span className="flex min-w-0 flex-col leading-tight">
                <span className={cn("truncate text-[11.5px] font-bold", ch.connected ? "text-[#0F172A]" : "text-[#64748B]")}>
                  {ch.channel_name}
                </span>
                <span
                  className={cn(
                    "mt-0.5 inline-flex items-center gap-1 text-[10px] font-semibold",
                    ch.connected ? "text-[#059669]" : "text-[#94A3B8]",
                  )}
                >
                  <span className="relative flex h-1.5 w-1.5">
                    {ch.connected && (
                      <span className="absolute h-1.5 w-1.5 rounded-full bg-[#10B981] motion-safe:animate-ping" />
                    )}
                    <span className={cn("relative h-1.5 w-1.5 rounded-full", ch.connected ? "bg-[#10B981]" : "bg-[#CBD5E1]")} />
                  </span>
                  {ch.connected ? t("Aktif", "Live") : t("Belum terhubung", "Not connected")}
                </span>
              </span>
            </div>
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
