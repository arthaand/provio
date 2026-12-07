import { cn } from "@/lib/utils/format";

export function SentrixHexMark({
  variant = "blue",
  className,
}: {
  variant?: "blue" | "white";
  className?: string;
}) {
  const isWhite = variant === "white";
  return (
    <svg
      viewBox="0 0 64 64"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      className={cn("h-12 w-12 shrink-0", className)}
      aria-hidden="true"
    >
      <defs>
        <linearGradient id="sentrix-hex-blue" x1="8" y1="4" x2="56" y2="60" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#1E6BFF" />
          <stop offset="55%" stopColor="#1251E8" />
          <stop offset="100%" stopColor="#0A3BC2" />
        </linearGradient>
      </defs>
      {/* Rounded vertical-point hexagon */}
      <path
        d="M28.6 4.9C30.7 3.7 33.3 3.7 35.4 4.9L54.6 16C56.7 17.2 58 19.5 58 21.9V42.1C58 44.5 56.7 46.8 54.6 48L35.4 59.1C33.3 60.3 30.7 60.3 28.6 59.1L9.4 48C7.3 46.8 6 44.5 6 42.1V21.9C6 19.5 7.3 17.2 9.4 16L28.6 4.9Z"
        fill={isWhite ? "#FFFFFF" : "url(#sentrix-hex-blue)"}
      />
      {/* Geometric angular S ribbon */}
      <path
        d="M42.5 22.2L32 16.2L19.5 23.4V29.8L37.2 39.8L32 42.8L22.2 37.2L18.2 41.8L32 49.8L44.5 42.6V36.2L26.8 26.2L32 23.2L38.5 26.9L42.5 22.2Z"
        fill={isWhite ? "#1E5BF0" : "#FFFFFF"}
      />
    </svg>
  );
}

export function SentrixBrand({
  theme = "dark",
  size = "md",
  className,
}: {
  theme?: "dark" | "light";
  size?: "sm" | "md" | "lg";
  className?: string;
}) {
  const isLightText = theme === "light";
  const iconSize = size === "lg" ? "h-14 w-14" : size === "sm" ? "h-10 w-10" : "h-13 w-13";
  const titleSize = size === "lg" ? "text-[26px]" : size === "sm" ? "text-xl" : "text-[25px]";
  const subSize = size === "sm" ? "text-xs" : "text-[13.5px]";

  return (
    <div className={cn("inline-flex items-center gap-3.5", className)}>
      <SentrixHexMark
        variant={isLightText ? "white" : "blue"}
        className={cn(iconSize, isLightText ? "drop-shadow-[0_6px_16px_rgba(8,25,90,0.22)]" : "drop-shadow-[0_6px_14px_rgba(18,81,232,0.24)]")}
      />
      <div className="leading-tight">
        <p
          className={cn(
            "font-extrabold tracking-[0.04em]",
            titleSize,
            isLightText ? "text-white" : "text-[#0B132B]",
          )}
        >
          SENTRIX
        </p>
        <p
          className={cn(
            "mt-0.5 font-normal",
            subSize,
            isLightText ? "text-blue-100/95" : "text-[#475569]",
          )}
        >
          Central Inventory Platform
        </p>
      </div>
    </div>
  );
}
