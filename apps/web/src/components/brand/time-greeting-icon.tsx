"use client";

export type GreetingPeriod = "morning" | "noon" | "evening" | "night";

export function getTimeGreetingMeta(): { text: string; period: GreetingPeriod } {
  const h = new Date().getHours();
  if (h >= 5 && h < 11) return { text: "Selamat Pagi", period: "morning" };
  if (h >= 11 && h < 15) return { text: "Selamat Siang", period: "noon" };
  if (h >= 15 && h < 18) return { text: "Selamat Sore", period: "evening" };
  return { text: "Selamat Malam", period: "night" };
}

export function TimeGreetingIcon({ period }: { period: GreetingPeriod }) {
  if (period === "morning") {
    return (
      <span
        aria-hidden="true"
        className="relative inline-flex h-8 w-8 shrink-0 items-center justify-center overflow-hidden rounded-xl bg-gradient-to-b from-sky-300 via-amber-200 to-orange-300 shadow-[0_3px_10px_rgba(251,146,60,0.38)] ring-1 ring-amber-300/60 sm:h-9 sm:w-9"
      >
        <svg viewBox="0 0 36 36" className="h-full w-full">
          <g className="animate-provio-sunrise">
            <circle cx="18" cy="21" r="8.5" fill="#FDE047" opacity="0.45" />
            <circle cx="18" cy="21" r="6" fill="#F59E0B" />
            <circle cx="18" cy="21" r="4.5" fill="#FEF08A" />
          </g>
          <g className="animate-provio-cloud">
            <path
              d="M7 15.5a3 3 0 0 1 5.6-1.4A2.4 2.4 0 0 1 16 16.3a2.2 2.2 0 0 1-2.2 2.2H8.5A2.5 2.5 0 0 1 7 15.5Z"
              fill="#FFFFFF"
              opacity="0.92"
            />
          </g>
          <rect x="0" y="25" width="36" height="11" fill="#FB923C" opacity="0.4" />
          <line x1="4" y1="25" x2="32" y2="25" stroke="#FFF7ED" strokeWidth="1.4" strokeLinecap="round" opacity="0.85" />
        </svg>
      </span>
    );
  }

  if (period === "noon") {
    return (
      <span
        aria-hidden="true"
        className="relative inline-flex h-8 w-8 shrink-0 items-center justify-center overflow-hidden rounded-xl bg-gradient-to-b from-sky-400 via-sky-500 to-blue-500 shadow-[0_3px_10px_rgba(14,165,233,0.42)] ring-1 ring-sky-300/60 sm:h-9 sm:w-9"
      >
        <svg viewBox="0 0 36 36" className="h-full w-full">
          <g className="animate-provio-sunspin" stroke="#FEF08A" strokeWidth="1.8" strokeLinecap="round">
            <line x1="18" y1="4.5" x2="18" y2="7.5" />
            <line x1="18" y1="24.5" x2="18" y2="27.5" />
            <line x1="6.5" y1="16" x2="9.5" y2="16" />
            <line x1="26.5" y1="16" x2="29.5" y2="16" />
            <line x1="10" y1="8" x2="12.1" y2="10.1" />
            <line x1="23.9" y1="21.9" x2="26" y2="24" />
            <line x1="26" y1="8" x2="23.9" y2="10.1" />
            <line x1="12.1" y1="21.9" x2="10" y2="24" />
          </g>
          <circle cx="18" cy="16" r="6" fill="#FACC15" />
          <circle cx="18" cy="16" r="4.3" fill="#FEF9C3" />
          <g className="animate-provio-cloud">
            <path
              d="M15 26a3.2 3.2 0 0 1 6.1-1.3A2.6 2.6 0 0 1 25 27.1a2.4 2.4 0 0 1-2.4 2.4h-6.2A2.6 2.6 0 0 1 15 26Z"
              fill="#FFFFFF"
              opacity="0.95"
            />
          </g>
        </svg>
      </span>
    );
  }

  if (period === "evening") {
    return (
      <span
        aria-hidden="true"
        className="relative inline-flex h-8 w-8 shrink-0 items-center justify-center overflow-hidden rounded-xl bg-gradient-to-b from-indigo-600 via-rose-500 to-amber-400 shadow-[0_3px_12px_rgba(244,63,94,0.42)] ring-1 ring-orange-300/50 sm:h-9 sm:w-9"
      >
        <svg viewBox="0 0 36 36" className="h-full w-full">
          <g className="animate-provio-sunrise">
            <circle cx="18" cy="22" r="9.5" fill="#FDE047" opacity="0.32" />
            <circle cx="18" cy="22" r="6.5" fill="#FB923C" />
            <circle cx="18" cy="22" r="4.6" fill="#FEF08A" />
          </g>
          <g className="animate-provio-cloud">
            <path
              d="M6.5 13.5a2.8 2.8 0 0 1 5.3-1.2 2.2 2.2 0 0 1 3.2 2 2 2 0 0 1-2 2H8.2a2.2 2.2 0 0 1-1.7-2.8Z"
              fill="#FFE4E6"
              opacity="0.88"
            />
          </g>
          <rect x="0" y="25" width="36" height="11" fill="#4C1D95" opacity="0.48" />
          <line x1="9" y1="28" x2="27" y2="28" stroke="#FDE68A" strokeWidth="1.3" strokeLinecap="round" opacity="0.8" />
          <line x1="13" y1="31" x2="23" y2="31" stroke="#FDBA74" strokeWidth="1.2" strokeLinecap="round" opacity="0.65" />
        </svg>
      </span>
    );
  }

  return (
    <span
      aria-hidden="true"
      className="relative inline-flex h-8 w-8 shrink-0 items-center justify-center overflow-hidden rounded-xl bg-gradient-to-b from-slate-900 via-indigo-950 to-violet-950 shadow-[0_3px_12px_rgba(99,102,241,0.42)] ring-1 ring-indigo-400/40 sm:h-9 sm:w-9"
    >
      <svg viewBox="0 0 36 36" className="h-full w-full">
        <circle cx="9" cy="10" r="1.2" fill="#FEF08A" className="animate-provio-twinkle" />
        <circle
          cx="27.5"
          cy="9.5"
          r="1.4"
          fill="#E0E7FF"
          className="animate-provio-twinkle"
          style={{ animationDelay: "0.7s" }}
        />
        <circle
          cx="26"
          cy="24"
          r="1"
          fill="#FDE68A"
          className="animate-provio-twinkle"
          style={{ animationDelay: "1.3s" }}
        />
        <g className="animate-provio-moon">
          <path
            d="M21.5 11.2a7.2 7.2 0 1 0 3.3 12.1 5.6 5.6 0 0 1-3.3-12.1Z"
            fill="#FDE68A"
          />
        </g>
      </svg>
    </span>
  );
}
