import { cn } from "@/lib/utils/format";

export type ChannelCode =
  | "LOOPA"
  | "SHOPEE"
  | "TOKOPEDIA"
  | "TIKTOK"
  | "TIKTOK_SHOP"
  | "LAZADA"
  | "WOOCOMMERCE"
  | "SHOPIFY"
  | "OFFLINE_POS";

export function LoopaBadge({ className }: { className?: string }) {
  return (
    // eslint-disable-next-line @next/next/no-img-element -- crisp official Loopa app icon across arbitrary badge sizes
    <img
      src="/brand/loopa-icon.png"
      alt="Loopa"
      decoding="async"
      className={cn("h-6 w-6 shrink-0 object-contain select-none", className)}
    />
  );
}

export function LoopaWordmark({ className }: { className?: string }) {
  return (
    // eslint-disable-next-line @next/next/no-img-element -- official Loopa wordmark
    <img
      src="/brand/loopa-logo.png"
      alt="Loopa"
      decoding="async"
      className={cn("h-7 w-auto shrink-0 object-contain select-none", className)}
    />
  );
}

export function ShopeeBadge({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" fill="none" className={cn("h-6 w-6 shrink-0", className)} aria-hidden="true">
      <rect width="32" height="32" rx="8" fill="#EE4D2D" />
      <path
        d="M12.2 11.5V10.3C12.2 8.2 13.9 6.5 16 6.5C18.1 6.5 19.8 8.2 19.8 10.3V11.5"
        stroke="#FFFFFF"
        strokeWidth="1.9"
        strokeLinecap="round"
      />
      <path
        d="M8.5 11.5H23.5L22.2 24.3C22.1 25.3 21.3 26 20.3 26H11.7C10.7 26 9.9 25.3 9.8 24.3L8.5 11.5Z"
        fill="#FFFFFF"
      />
      <path
        d="M18.1 15.8C17.8 14.9 17 14.4 15.9 14.4C14.7 14.4 13.9 15 13.9 16C13.9 16.9 14.7 17.3 16.2 17.8C17.9 18.3 18.8 19.1 18.8 20.4C18.8 22 17.5 23 15.7 23C14.1 23 13 22.2 12.6 21"
        stroke="#EE4D2D"
        strokeWidth="1.9"
        strokeLinecap="round"
      />
    </svg>
  );
}

export function TokopediaBadge({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" fill="none" className={cn("h-6 w-6 shrink-0", className)} aria-hidden="true">
      <rect width="32" height="32" rx="8" fill="#00AA5B" />
      <path
        d="M12.5 10.5C12.5 8.6 14.1 7 16 7C17.9 7 19.5 8.6 19.5 10.5"
        stroke="#FFFFFF"
        strokeWidth="1.9"
        strokeLinecap="round"
      />
      <rect x="7.5" y="10.5" width="17" height="14.5" rx="4" fill="#FFFFFF" fillOpacity="0.16" />
      <circle cx="13" cy="17" r="3.2" fill="#FFFFFF" />
      <circle cx="19" cy="17" r="3.2" fill="#FFFFFF" />
      <circle cx="13.2" cy="17" r="1.4" fill="#0F172A" />
      <circle cx="18.8" cy="17" r="1.4" fill="#0F172A" />
      <polygon points="16,19 14.2,21.8 17.8,21.8" fill="#FFC400" />
    </svg>
  );
}

export function TikTokBadge({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" fill="none" className={cn("h-6 w-6 shrink-0", className)} aria-hidden="true">
      <rect width="32" height="32" rx="8" fill="#11131A" />
      <path
        d="M17.8 7.8V18.8C17.8 20.6 16.3 22 14.5 22C12.7 22 11.3 20.6 11.3 18.8C11.3 17 12.7 15.6 14.5 15.6V12.9C11.2 12.9 8.6 15.5 8.6 18.8C8.6 22 11.2 24.7 14.5 24.7C17.8 24.7 20.4 22 20.4 18.8V12.8C21.7 13.7 23.2 14.2 24.9 14.2V11.6C22.4 11.5 20.5 9.9 20.2 7.8H17.8Z"
        fill="#25F4EE"
        transform="translate(-0.9, -0.7)"
      />
      <path
        d="M17.8 7.8V18.8C17.8 20.6 16.3 22 14.5 22C12.7 22 11.3 20.6 11.3 18.8C11.3 17 12.7 15.6 14.5 15.6V12.9C11.2 12.9 8.6 15.5 8.6 18.8C8.6 22 11.2 24.7 14.5 24.7C17.8 24.7 20.4 22 20.4 18.8V12.8C21.7 13.7 23.2 14.2 24.9 14.2V11.6C22.4 11.5 20.5 9.9 20.2 7.8H17.8Z"
        fill="#FE2C55"
        transform="translate(0.9, 0.7)"
      />
      <path
        d="M17.8 7.8V18.8C17.8 20.6 16.3 22 14.5 22C12.7 22 11.3 20.6 11.3 18.8C11.3 17 12.7 15.6 14.5 15.6V12.9C11.2 12.9 8.6 15.5 8.6 18.8C8.6 22 11.2 24.7 14.5 24.7C17.8 24.7 20.4 22 20.4 18.8V12.8C21.7 13.7 23.2 14.2 24.9 14.2V11.6C22.4 11.5 20.5 9.9 20.2 7.8H17.8Z"
        fill="#FFFFFF"
      />
    </svg>
  );
}

export function TikTokTokopediaBadge({ className }: { className?: string }) {
  return (
    <span className="inline-flex shrink-0 items-center -space-x-1.5" aria-label="TikTok Shop & Tokopedia">
      <TikTokBadge className={cn("relative z-10 ring-2 ring-white", className)} />
      <TokopediaBadge className={cn("ring-2 ring-white", className)} />
    </span>
  );
}

export function LazadaBadge({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" fill="none" className={cn("h-6 w-6 shrink-0", className)} aria-hidden="true">
      <rect width="32" height="32" rx="8" fill="#1E35D8" />
      <path
        d="M16 25L7.2 18.6C5.6 17.4 5.2 15.1 6.3 13.3C7.5 11.3 10.2 10.9 12.2 12.3L16 15L19.8 12.3C21.8 10.9 24.5 11.3 25.7 13.3C26.8 15.1 26.4 17.4 24.8 18.6L16 25Z"
        fill="#FF4D4F"
      />
    </svg>
  );
}

export function ShopifyBadge({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" fill="none" className={cn("h-6 w-6 shrink-0", className)} aria-hidden="true">
      <rect width="32" height="32" rx="8" fill="#7AB55C" />
      <path d="M12.5 11.5C12.5 9.5 14 8 16 8C18 8 19.5 9.5 19.5 11.5" stroke="#FFFFFF" strokeWidth="1.8" />
      <path d="M9.5 11.5H22.5L23.5 24.5H8.5L9.5 11.5Z" fill="#FFFFFF" />
      <text x="16" y="21" textAnchor="middle" fill="#5E8E3E" fontSize="9.5" fontWeight="800" fontFamily="system-ui">
        S
      </text>
    </svg>
  );
}

export function WooCommerceBadge({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" fill="none" className={cn("h-6 w-6 shrink-0", className)} aria-hidden="true">
      <rect width="32" height="32" rx="8" fill="#7F54B3" />
      <text x="16" y="20" textAnchor="middle" fill="#FFFFFF" fontSize="10.5" fontWeight="800" fontFamily="system-ui">
        W
      </text>
    </svg>
  );
}

export function OfflinePosBadge({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" fill="none" className={cn("h-6 w-6 shrink-0", className)} aria-hidden="true">
      <rect width="32" height="32" rx="8" fill="#0F172A" />
      <rect x="8" y="9" width="16" height="10" rx="2" stroke="#FFFFFF" strokeWidth="1.8" />
      <path d="M6.5 22.5H25.5" stroke="#38BDF8" strokeWidth="2.2" strokeLinecap="round" />
    </svg>
  );
}

export function ChannelBadge({ channel, className }: { channel: string; className?: string }) {
  const norm = channel.toUpperCase();
  if (norm.includes("SHOPEE")) return <ShopeeBadge className={className} />;
  if (norm.includes("TIKTOK") && norm.includes("TOKOPEDIA")) return <TikTokTokopediaBadge className={className} />;
  if (norm.includes("TOKOPEDIA")) return <TokopediaBadge className={className} />;
  if (norm.includes("TIKTOK")) return <TikTokBadge className={className} />;
  if (norm.includes("LAZADA")) return <LazadaBadge className={className} />;
  if (norm.includes("SHOPIFY")) return <ShopifyBadge className={className} />;
  if (norm.includes("WOO")) return <WooCommerceBadge className={className} />;
  if (norm.includes("POS") || norm.includes("OFFLINE")) return <OfflinePosBadge className={className} />;
  return <LoopaBadge className={className} />;
}
