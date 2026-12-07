"use client";

import { useState } from "react";
import { cn } from "@/lib/utils/format";
import { SentrixBrand } from "./sentrix-brand";

const SLIDES = [
  {
    title: ["Pusat Inventori", "Omnichannel untuk", "Bisnis Online Anda"],
    description:
      "Kelola stok, gudang, pesanan, dan sinkronisasi semua marketplace dalam satu platform.",
  },
  {
    title: ["Sinkronisasi Stok", "Real-Time Tanpa", "Risiko Overselling"],
    description:
      "Alokasi stok otomatis ke Shopee, Tokopedia, TikTok Shop, Lazada, dan Loopa dari satu pusat kendali.",
  },
  {
    title: ["Kontrol Multi-Gudang", "dan Rekonsiliasi", "Lebih Terukur"],
    description:
      "Pantau mutasi stok, reservasi pesanan, dan akurasi inventori lintas channel secara terverifikasi.",
  },
] as const;

export function LoginShowcase() {
  const [activeSlide, setActiveSlide] = useState(0);
  const slide = SLIDES[activeSlide];

  return (
    <section
      aria-label="Informasi platform SENTRIX"
      className="relative flex flex-col justify-between overflow-hidden bg-gradient-to-br from-[#235DF4] via-[#3454EE] to-[#264BE2] px-7 py-8 text-white sm:px-11 sm:py-10 lg:min-h-screen xl:px-14 xl:py-11"
    >
      {/* Decorative curved gradient waves & ambient glows matching reference */}
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -top-28 -right-24 h-[430px] w-[430px] rounded-full bg-gradient-to-bl from-[#8F8CFF]/55 via-[#6C6FF8]/30 to-transparent"
      />
      <div
        aria-hidden="true"
        className="pointer-events-none absolute top-16 -right-32 h-[520px] w-[420px] rounded-full bg-gradient-to-l from-[#7B7AF9]/35 via-[#585DF2]/15 to-transparent blur-2xl"
      />
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -bottom-36 -right-16 h-[320px] w-[460px] rotate-[-10deg] rounded-[100%] bg-gradient-to-tl from-[#7E78FA]/50 via-[#5958EF]/25 to-transparent"
      />
      <div
        aria-hidden="true"
        className="pointer-events-none absolute top-1/2 left-1/2 h-[380px] w-[460px] -translate-x-1/2 -translate-y-1/3 rounded-full bg-[radial-gradient(circle,rgba(147,205,255,0.34)_0%,rgba(59,95,245,0)_70%)]"
      />

      {/* Top Brand + Hero Copy */}
      <div className="relative z-10 max-w-xl">
        <SentrixBrand theme="light" size="md" />

        <div className="mt-7 sm:mt-8">
          <h2 className="text-[28px] leading-[1.18] font-extrabold tracking-[-0.015em] text-white sm:text-[34px] xl:text-[38px]">
            {slide.title.map((line) => (
              <span key={line} className="block">
                {line}
              </span>
            ))}
          </h2>
          <p className="mt-3.5 max-w-[470px] text-[14.5px] leading-[1.6] text-blue-50/90 sm:text-[15.5px]">
            {slide.description}
          </p>
        </div>
      </div>

      {/* Centerpiece 3D-styled Laptop, Warehouse, Boxes & Floating Marketplace Icons */}
      <div className="relative z-10 my-4 flex items-center justify-center sm:my-5">
        <OmnichannelArtwork />
      </div>

      {/* Bottom 4 Feature Pillars + Pagination Dots */}
      <div className="relative z-10">
        <div className="mx-auto grid max-w-lg grid-cols-2 gap-x-4 gap-y-5 sm:grid-cols-4 sm:gap-x-3">
          <FeaturePillar icon={<CubeSyncIcon />} line1="Sinkronisasi" line2="Multi-Channel" />
          <FeaturePillar icon={<MultiWarehouseIcon />} line1="Multi" line2="Gudang" />
          <FeaturePillar icon={<ProfitChartIcon />} line1="Laporan &" line2="Profitabilitas" />
          <FeaturePillar icon={<ShieldVerifiedIcon />} line1="Akurat &" line2="Terverifikasi" />
        </div>

        {/* Slide Indicator Dots */}
        <div className="mt-6 flex items-center justify-center gap-2.5" role="tablist" aria-label="Slide keunggulan SENTRIX">
          {SLIDES.map((item, idx) => {
            const active = idx === activeSlide;
            return (
              <button
                key={item.title[0]}
                type="button"
                role="tab"
                aria-selected={active}
                aria-label={`Slide ${idx + 1}`}
                onClick={() => setActiveSlide(idx)}
                className={cn(
                  "h-2.5 w-2.5 rounded-full transition-all duration-200",
                  active ? "scale-110 bg-white shadow-[0_0_8px_rgba(255,255,255,0.8)]" : "bg-white/40 hover:bg-white/65",
                )}
              />
            );
          })}
        </div>
      </div>
    </section>
  );
}

function FeaturePillar({
  icon,
  line1,
  line2,
}: {
  icon: React.ReactNode;
  line1: string;
  line2: string;
}) {
  return (
    <div className="flex flex-col items-center text-center">
      <div className="mb-2 flex h-9 w-9 items-center justify-center text-white/95">{icon}</div>
      <p className="text-[12.5px] leading-[1.35] font-medium text-white/95 sm:text-[13px]">
        <span className="block">{line1}</span>
        <span className="block">{line2}</span>
      </p>
    </div>
  );
}

function OmnichannelArtwork() {
  return (
    <div className="relative w-full max-w-[540px] select-none">
      <svg
        viewBox="0 0 560 360"
        fill="none"
        xmlns="http://www.w3.org/2000/svg"
        className="h-auto w-full drop-shadow-[0_20px_35px_rgba(11,27,95,0.32)]"
        role="img"
        aria-label="Ilustrasi dashboard SENTRIX terhubung dengan gudang dan berbagai marketplace"
      >
        <defs>
          {/* Ambient radial glow */}
          <radialGradient id="hero-center-glow" cx="54%" cy="50%" r="48%">
            <stop offset="0%" stopColor="#B8E1FF" stopOpacity="0.48" />
            <stop offset="55%" stopColor="#6D9BFF" stopOpacity="0.18" />
            <stop offset="100%" stopColor="#3556EE" stopOpacity="0" />
          </radialGradient>

          {/* Floor shadow */}
          <radialGradient id="floor-shadow" cx="50%" cy="50%" r="50%">
            <stop offset="0%" stopColor="#0E257A" stopOpacity="0.58" />
            <stop offset="65%" stopColor="#19379E" stopOpacity="0.24" />
            <stop offset="100%" stopColor="#2448C8" stopOpacity="0" />
          </radialGradient>

          {/* Orbital glowing ring */}
          <linearGradient id="orbit-stroke" x1="40" y1="220" x2="520" y2="160" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="#FFFFFF" stopOpacity="0.75" />
            <stop offset="35%" stopColor="#93E2FF" stopOpacity="0.9" />
            <stop offset="70%" stopColor="#FFFFFF" stopOpacity="0.25" />
            <stop offset="100%" stopColor="#C4D7FF" stopOpacity="0.8" />
          </linearGradient>

          {/* Warehouse gradients */}
          <linearGradient id="wh-wall" x1="20" y1="100" x2="160" y2="250" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="#DCE8FF" stopOpacity="0.92" />
            <stop offset="100%" stopColor="#9BB7F6" stopOpacity="0.85" />
          </linearGradient>
          <linearGradient id="wh-roof" x1="10" y1="85" x2="175" y2="128" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="#2B67F6" />
            <stop offset="100%" stopColor="#1A45B8" />
          </linearGradient>
          <linearGradient id="wh-bay" x1="80" y1="145" x2="80" y2="245" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="#1B2E5E" />
            <stop offset="100%" stopColor="#2D4A8A" />
          </linearGradient>

          {/* Laptop gradients */}
          <linearGradient id="laptop-bezel" x1="145" y1="108" x2="410" y2="275" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="#132347" />
            <stop offset="100%" stopColor="#09132C" />
          </linearGradient>
          <linearGradient id="laptop-base-top" x1="145" y1="268" x2="465" y2="312" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="#F0F5FF" />
            <stop offset="55%" stopColor="#C9D8F4" />
            <stop offset="100%" stopColor="#9FB5E4" />
          </linearGradient>
          <linearGradient id="laptop-base-edge" x1="145" y1="295" x2="470" y2="322" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="#8DA5D9" />
            <stop offset="50%" stopColor="#B8CBF0" />
            <stop offset="100%" stopColor="#6D86C4" />
          </linearGradient>
          <linearGradient id="chart-area" x1="265" y1="186" x2="265" y2="228" gradientUnits="userSpaceOnUse">
            <stop offset="0%" stopColor="#2F7BFF" stopOpacity="0.48" />
            <stop offset="100%" stopColor="#2F7BFF" stopOpacity="0.03" />
          </linearGradient>

          {/* Marketplace icon gradients */}
          <linearGradient id="badge-loopa" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0%" stopColor="#2A85FF" />
            <stop offset="100%" stopColor="#0E54D8" />
          </linearGradient>
          <linearGradient id="badge-shopee" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0%" stopColor="#FF7337" />
            <stop offset="100%" stopColor="#EE4D2D" />
          </linearGradient>
          <linearGradient id="badge-lazada-bg" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0%" stopColor="#2338E2" />
            <stop offset="100%" stopColor="#5B24D6" />
          </linearGradient>
          <linearGradient id="badge-lazada-heart" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0%" stopColor="#FF8A00" />
            <stop offset="55%" stopColor="#FF3D57" />
            <stop offset="100%" stopColor="#F50087" />
          </linearGradient>

          {/* Soft drop shadow for floating marketplace tiles */}
          <filter id="tile-shadow" x="-25%" y="-20%" width="150%" height="155%">
            <feDropShadow dx="0" dy="10" stdDeviation="8" floodColor="#0B1D6E" floodOpacity="0.34" />
          </filter>
          <filter id="box-shadow" x="-20%" y="-20%" width="140%" height="150%">
            <feDropShadow dx="0" dy="8" stdDeviation="6" floodColor="#0B1D6E" floodOpacity="0.35" />
          </filter>
        </defs>

        {/* Ambient center glow + floor reflection */}
        <ellipse cx="300" cy="185" rx="245" ry="150" fill="url(#hero-center-glow)" />
        <ellipse cx="290" cy="312" rx="215" ry="26" fill="url(#floor-shadow)" />

        {/* Back orbital arc */}
        <ellipse
          cx="292"
          cy="218"
          rx="236"
          ry="56"
          transform="rotate(-6 292 218)"
          stroke="url(#orbit-stroke)"
          strokeWidth="2.2"
          strokeDasharray="6 4"
          opacity="0.55"
        />

        {/* ==================== 3D WAREHOUSE (LEFT BACKGROUND) ==================== */}
        <g opacity="0.95">
          {/* Warehouse main body */}
          <polygon points="18,128 96,94 174,126 174,244 18,244" fill="url(#wh-wall)" />
          {/* Horizontal cladding lines */}
          <line x1="26" y1="146" x2="166" y2="146" stroke="#89A8EE" strokeWidth="1" opacity="0.55" />
          <line x1="26" y1="160" x2="166" y2="160" stroke="#89A8EE" strokeWidth="1" opacity="0.55" />
          {/* Roof overhang */}
          <polygon points="10,131 96,90 182,128 175,136 96,100 17,139" fill="url(#wh-roof)" />
          {/* Open warehouse bay */}
          <rect x="42" y="166" width="96" height="78" rx="3" fill="url(#wh-bay)" />
          {/* Roller shutter slats at top of bay */}
          <rect x="42" y="166" width="96" height="14" fill="#6D8EDB" opacity="0.7" />
          <line x1="42" y1="171" x2="138" y2="171" stroke="#DCE8FF" strokeWidth="1" opacity="0.6" />
          <line x1="42" y1="176" x2="138" y2="176" stroke="#DCE8FF" strokeWidth="1" opacity="0.6" />
          {/* Interior shelves & boxes */}
          <line x1="50" y1="204" x2="128" y2="204" stroke="#7FA1E8" strokeWidth="2" />
          <line x1="50" y1="224" x2="128" y2="224" stroke="#7FA1E8" strokeWidth="2" />
          <rect x="55" y="190" width="16" height="13" rx="1.5" fill="#D59B62" />
          <rect x="75" y="192" width="14" height="11" rx="1.5" fill="#C4864C" />
          <rect x="95" y="189" width="18" height="14" rx="1.5" fill="#DDA56D" />
          <rect x="54" y="210" width="18" height="13" rx="1.5" fill="#C98A50" />
          <rect x="77" y="211" width="16" height="12" rx="1.5" fill="#DFA770" />
          <rect x="98" y="210" width="15" height="13" rx="1.5" fill="#BA7B43" />
          {/* Safety bollard */}
          <rect x="30" y="220" width="6" height="24" rx="2" fill="#FBBF24" />
          <rect x="30" y="227" width="6" height="5" fill="#003D80" />
          <rect x="30" y="236" width="6" height="4" fill="#003D80" />
        </g>

        {/* ==================== 3D PERSPECTIVE LAPTOP (CENTER) ==================== */}
        <g>
          {/* Laptop Screen Outer Lid */}
          <path
            d="M148 116C148 110.5 152.5 106 158 106H396C401.5 106 406 110.5 408 116L424 268H164L148 116Z"
            fill="url(#laptop-bezel)"
            stroke="#5D87F5"
            strokeWidth="1.5"
          />
          {/* Camera dot */}
          <circle cx="278" cy="112" r="2" fill="#4B669E" />

          {/* Screen Inner Canvas (Skewed slightly to match lid angle) */}
          <g transform="matrix(1, 0, 0.095, 1, 157, 118)">
            {/* Dashboard App Background */}
            <rect x="0" y="0" width="242" height="140" rx="4" fill="#F3F7FF" />

            {/* Left Dark Navy Sidebar */}
            <path d="M0 4C0 1.8 1.8 0 4 0H46V140H4C1.8 140 0 138.2 0 136V4Z" fill="#0D2354" />
            {/* Mini SENTRIX Brand inside sidebar */}
            <polygon points="12,10 17,7 22,10 22,16 17,19 12,16" fill="#2B6FF8" />
            <rect x="25" y="10" width="16" height="4.5" rx="1.5" fill="#FFFFFF" opacity="0.92" />
            {/* Sidebar nav items */}
            <rect x="7" y="27" width="32" height="8" rx="2.5" fill="#007AFF" />
            <rect x="9" y="41" width="26" height="5" rx="2" fill="#6D88C4" opacity="0.55" />
            <rect x="9" y="52" width="29" height="5" rx="2" fill="#6D88C4" opacity="0.45" />
            <rect x="9" y="63" width="24" height="5" rx="2" fill="#6D88C4" opacity="0.45" />
            <rect x="9" y="74" width="28" height="5" rx="2" fill="#6D88C4" opacity="0.45" />
            <rect x="9" y="85" width="22" height="5" rx="2" fill="#6D88C4" opacity="0.45" />
            <rect x="9" y="96" width="25" height="5" rx="2" fill="#6D88C4" opacity="0.35" />

            {/* Top Header Bar */}
            <rect x="46" y="0" width="196" height="16" fill="#FFFFFF" />
            <rect x="54" y="5" width="46" height="5.5" rx="2.5" fill="#DCE6F7" />
            <circle cx="222" cy="8" r="3.5" fill="#007AFF" opacity="0.85" />
            <circle cx="231" cy="8" r="3.5" fill="#10B981" opacity="0.85" />

            {/* 4 KPI Stat Cards */}
            <g transform="translate(53, 22)">
              <rect x="0" y="0" width="41" height="24" rx="3.5" fill="#FFFFFF" />
              <rect x="5" y="5" width="18" height="3" rx="1.5" fill="#94A3B8" />
              <text x="5" y="16" fill="#0F172A" fontSize="6.8" fontWeight="800" fontFamily="system-ui, sans-serif">
                2.500
              </text>
              <rect x="5" y="19.5" width="26" height="2" rx="1" fill="#007AFF" />

              <rect x="46" y="0" width="41" height="24" rx="3.5" fill="#FFFFFF" />
              <rect x="51" y="5" width="18" height="3" rx="1.5" fill="#94A3B8" />
              <text x="51" y="16" fill="#0F172A" fontSize="6.8" fontWeight="800" fontFamily="system-ui, sans-serif">
                1.850
              </text>
              <rect x="51" y="19.5" width="22" height="2" rx="1" fill="#0EA5E9" />

              <rect x="92" y="0" width="43" height="24" rx="3.5" fill="#FFFFFF" />
              <rect x="97" y="5" width="20" height="3" rx="1.5" fill="#94A3B8" />
              <text x="97" y="16" fill="#0F172A" fontSize="6.5" fontWeight="800" fontFamily="system-ui, sans-serif">
                126.400
              </text>
              <rect x="97" y="19.5" width="30" height="2" rx="1" fill="#10B981" />

              <rect x="140" y="0" width="42" height="24" rx="3.5" fill="#FFFFFF" />
              <rect x="145" y="5" width="19" height="3" rx="1.5" fill="#94A3B8" />
              <text x="145" y="16" fill="#0F172A" fontSize="6.2" fontWeight="800" fontFamily="system-ui, sans-serif">
                58,7Jt
              </text>
              <rect x="145" y="19.5" width="28" height="2" rx="1" fill="#6366F1" />
            </g>

            {/* Middle Row: Area Chart + Donut Chart */}
            <g transform="translate(53, 51)">
              {/* Area Chart Card */}
              <rect x="0" y="0" width="124" height="44" rx="4" fill="#FFFFFF" />
              <rect x="7" y="6" width="38" height="3.5" rx="1.5" fill="#64748B" opacity="0.6" />
              <path
                d="M7 35 C22 29, 30 19, 44 24 C58 29, 68 15, 83 18 C96 20, 105 11, 117 14 L117 38 L7 38 Z"
                fill="url(#chart-area)"
              />
              <path
                d="M7 35 C22 29, 30 19, 44 24 C58 29, 68 15, 83 18 C96 20, 105 11, 117 14"
                stroke="#007AFF"
                strokeWidth="2"
                strokeLinecap="round"
              />

              {/* Donut Chart Card */}
              <rect x="130" y="0" width="52" height="44" rx="4" fill="#FFFFFF" />
              <circle cx="156" cy="23" r="13" stroke="#E2E8F0" strokeWidth="6" />
              <circle
                cx="156"
                cy="23"
                r="13"
                stroke="#0EA5E9"
                strokeWidth="6"
                strokeDasharray="52 40"
                transform="rotate(-90 156 23)"
              />
              <circle
                cx="156"
                cy="23"
                r="13"
                stroke="#0062CC"
                strokeWidth="6"
                strokeDasharray="26 66"
                transform="rotate(110 156 23)"
              />
            </g>

            {/* Bottom Row: Bar Chart Card */}
            <g transform="translate(53, 100)">
              <rect x="0" y="0" width="182" height="34" rx="4" fill="#FFFFFF" />
              <rect x="7" y="5" width="42" height="3.5" rx="1.5" fill="#64748B" opacity="0.55" />
              {/* Crisp Bars */}
              <rect x="14" y="20" width="8" height="10" rx="1.5" fill="#93C5FD" />
              <rect x="28" y="15" width="8" height="15" rx="1.5" fill="#3B82F6" />
              <rect x="42" y="18" width="8" height="12" rx="1.5" fill="#60A5FA" />
              <rect x="56" y="11" width="8" height="19" rx="1.5" fill="#0062CC" />
              <rect x="70" y="14" width="8" height="16" rx="1.5" fill="#007AFF" />
              <rect x="84" y="19" width="8" height="11" rx="1.5" fill="#93C5FD" />
              <rect x="98" y="12" width="8" height="18" rx="1.5" fill="#0062CC" />
              {/* Mini right summary lines */}
              <rect x="122" y="12" width="48" height="4" rx="2" fill="#CCE4FF" />
              <rect x="122" y="20" width="36" height="4" rx="2" fill="#E0E7FF" />
            </g>
          </g>

          {/* Laptop Keyboard Deck (3D Perspective Base) */}
          <polygon points="164,268 424,268 476,304 196,314" fill="url(#laptop-base-top)" />
          {/* Keyboard dark recessed area */}
          <polygon points="184,273 414,273 442,292 204,298" fill="#465985" opacity="0.82" />
          {/* Subtle key grid lines */}
          <line x1="192" y1="279" x2="424" y2="279" stroke="#C8D7F5" strokeWidth="1" opacity="0.45" />
          <line x1="197" y1="285" x2="432" y2="285" stroke="#C8D7F5" strokeWidth="1" opacity="0.45" />
          <line x1="201" y1="291" x2="438" y2="291" stroke="#C8D7F5" strokeWidth="1" opacity="0.45" />
          {/* Trackpad */}
          <polygon points="292,298 352,296 364,305 302,307" fill="#B5C7EC" />
          {/* Laptop Front Thickness Lip */}
          <path
            d="M196 314L476 304V310C476 313 473 315 469 315.2L202 321C198.5 321 196 318.5 196 315.5V314Z"
            fill="url(#laptop-base-edge)"
          />
        </g>

        {/* Front Glowing Orbital Arc sweeping across */}
        <path
          d="M58 232 C110 278, 395 288, 512 208"
          stroke="url(#orbit-stroke)"
          strokeWidth="2.8"
          strokeLinecap="round"
          fill="none"
        />
        <circle cx="88" cy="249" r="3.5" fill="#FFFFFF" />
        <circle cx="468" cy="229" r="3" fill="#B9E6FF" />

        {/* ==================== 3 STACKED 3D CARDBOARD BOXES (FRONT LEFT) ==================== */}
        <g filter="url(#box-shadow)">
          {/* Bottom-Left Parcel */}
          <g transform="translate(56, 250)">
            <polygon points="0,14 28,2 56,14 28,26" fill="#E8B47D" />
            <polygon points="0,14 28,26 28,58 0,46" fill="#CE8E52" />
            <polygon points="28,26 56,14 56,46 28,58" fill="#A96B32" />
            {/* White Tape */}
            <polygon points="12,8.8 17,6.7 45,18.7 40,20.8" fill="#F8FAFC" opacity="0.9" />
            <polygon points="40,20.8 45,18.7 45,30 40,32" fill="#E2E8F0" opacity="0.85" />
          </g>

          {/* Bottom-Right Parcel */}
          <g transform="translate(108, 258)">
            <polygon points="0,14 30,2 60,14 30,26" fill="#ECC08E" />
            <polygon points="0,14 30,26 30,60 0,48" fill="#D29357" />
            <polygon points="30,26 60,14 60,48 30,60" fill="#AC6D34" />
            {/* White Tape */}
            <polygon points="13,8.5 18,6.5 48,18.5 43,20.5" fill="#F8FAFC" opacity="0.9" />
            <polygon points="43,20.5 48,18.5 48,31 43,33" fill="#E2E8F0" opacity="0.85" />
          </g>

          {/* Top Stacked Parcel */}
          <g transform="translate(82, 214)">
            <polygon points="0,13 27,2 54,13 27,24" fill="#F0C493" />
            <polygon points="0,13 27,24 27,54 0,43" fill="#D5965B" />
            <polygon points="27,24 54,13 54,43 27,54" fill="#B27238" />
            {/* White Tape */}
            <polygon points="11,8.4 16,6.4 43,17.4 38,19.4" fill="#FFFFFF" opacity="0.92" />
            <polygon points="38,19.4 43,17.4 43,28 38,30" fill="#E2E8F0" opacity="0.88" />
          </g>
        </g>

        {/* ==================== 5 FLOATING MARKETPLACE ICONS ==================== */}

        {/* 1. Loopa (Infinity Blue Badge - Left) */}
        <g transform="translate(72, 148)" filter="url(#tile-shadow)">
          <rect x="0" y="0" width="58" height="58" rx="15" fill="url(#badge-loopa)" stroke="#7BB4FF" strokeWidth="1.2" />
          <path
            d="M20.5 23.5C16.9 23.5 14 26.2 14 29.5C14 32.8 16.9 35.5 20.5 35.5C23.5 35.5 25.8 33.6 29 29.5C32.2 25.4 34.5 23.5 37.5 23.5C41.1 23.5 44 26.2 44 29.5C44 32.8 41.1 35.5 37.5 35.5C34.5 35.5 32.2 33.6 29 29.5C25.8 25.4 23.5 23.5 20.5 23.5Z"
            stroke="#FFFFFF"
            strokeWidth="4.2"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </g>

        {/* 2. Shopee (Top-Left above Laptop) */}
        <g transform="translate(182, 42)" filter="url(#tile-shadow)">
          <rect x="0" y="0" width="60" height="60" rx="16" fill="url(#badge-shopee)" stroke="#FFA07A" strokeWidth="1.2" />
          {/* Bag handle */}
          <path d="M23 22V19.5C23 15.6 26.1 12.5 30 12.5C33.9 12.5 37 15.6 37 19.5V22" stroke="#FFFFFF" strokeWidth="3" strokeLinecap="round" />
          {/* Bag body */}
          <path d="M16.5 22H43.5L41.2 46.2C41 47.8 39.7 49 38.1 49H21.9C20.3 49 19 47.8 18.8 46.2L16.5 22Z" fill="#FFFFFF" />
          {/* Orange S inside bag */}
          <path
            d="M33.6 29.5C33.2 28 31.7 27.1 29.9 27.1C27.8 27.1 26.3 28.2 26.3 29.8C26.3 31.4 27.7 32.1 30.3 32.9C33.4 33.8 34.9 35.1 34.9 37.5C34.9 40.3 32.6 42.1 29.5 42.1C26.7 42.1 24.7 40.8 24.1 38.7"
            stroke="#EE4D2D"
            strokeWidth="2.8"
            strokeLinecap="round"
          />
        </g>

        {/* 3. Tokopedia (Top-Right above Laptop) */}
        <g transform="translate(306, 30)" filter="url(#tile-shadow)">
          <rect x="0" y="0" width="58" height="58" rx="15" fill="#FFFFFF" />
          {/* Green bag */}
          <path d="M22.5 19.5C22.5 15.9 25.4 13 29 13C32.6 13 35.5 15.9 35.5 19.5" stroke="#00AA5B" strokeWidth="3" strokeLinecap="round" />
          <rect x="13" y="19" width="32" height="27" rx="7" fill="#00AA5B" />
          {/* Owl eyes */}
          <circle cx="23.5" cy="31" r="5.3" fill="#FFFFFF" />
          <circle cx="34.5" cy="31" r="5.3" fill="#FFFFFF" />
          <circle cx="24" cy="31" r="2.3" fill="#1E293B" />
          <circle cx="34" cy="31" r="2.3" fill="#1E293B" />
          {/* Owl beak */}
          <polygon points="29,34 26.2,38.5 31.8,38.5" fill="#FFC400" />
        </g>

        {/* 4. TikTok Shop (Upper-Right of Laptop) */}
        <g transform="translate(414, 72)" filter="url(#tile-shadow)">
          <rect x="0" y="0" width="58" height="58" rx="15" fill="#11131A" stroke="#383E52" strokeWidth="1.2" />
          {/* Cyan offset layer */}
          <path
            d="M32.5 15V34.2C32.5 37.3 29.9 39.8 26.8 39.8C23.7 39.8 21.2 37.3 21.2 34.2C21.2 31.1 23.7 28.6 26.8 28.6V24C21.1 24 16.6 28.6 16.6 34.2C16.6 39.8 21.1 44.4 26.8 44.4C32.4 44.4 37 39.8 37 34.2V23.8C39.2 25.4 41.9 26.3 44.8 26.3V21.8C40.5 21.6 37.1 18.7 36.6 15H32.5Z"
            fill="#25F4EE"
            transform="translate(-1.6, -1.2)"
          />
          {/* Pink/Red offset layer */}
          <path
            d="M32.5 15V34.2C32.5 37.3 29.9 39.8 26.8 39.8C23.7 39.8 21.2 37.3 21.2 34.2C21.2 31.1 23.7 28.6 26.8 28.6V24C21.1 24 16.6 28.6 16.6 34.2C16.6 39.8 21.1 44.4 26.8 44.4C32.4 44.4 37 39.8 37 34.2V23.8C39.2 25.4 41.9 26.3 44.8 26.3V21.8C40.5 21.6 37.1 18.7 36.6 15H32.5Z"
            fill="#FE2C55"
            transform="translate(1.6, 1.2)"
          />
          {/* Crisp white center note */}
          <path
            d="M32.5 15V34.2C32.5 37.3 29.9 39.8 26.8 39.8C23.7 39.8 21.2 37.3 21.2 34.2C21.2 31.1 23.7 28.6 26.8 28.6V24C21.1 24 16.6 28.6 16.6 34.2C16.6 39.8 21.1 44.4 26.8 44.4C32.4 44.4 37 39.8 37 34.2V23.8C39.2 25.4 41.9 26.3 44.8 26.3V21.8C40.5 21.6 37.1 18.7 36.6 15H32.5Z"
            fill="#FFFFFF"
          />
        </g>

        {/* 5. Lazada (Mid-Right of Laptop) */}
        <g transform="translate(418, 156)" filter="url(#tile-shadow)">
          <rect x="0" y="0" width="60" height="60" rx="16" fill="url(#badge-lazada-bg)" stroke="#746BFF" strokeWidth="1.2" />
          {/* Lazada Heart / 3D Wing Box */}
          <path
            d="M30 46.5L13.5 34.8C10.5 32.6 9.8 28.4 11.8 25.1C14.1 21.4 19.1 20.6 22.8 23.2L30 28.2L37.2 23.2C40.9 20.6 45.9 21.4 48.2 25.1C50.2 28.4 49.5 32.6 46.5 34.8L30 46.5Z"
            fill="url(#badge-lazada-heart)"
          />
          <text
            x="30"
            y="36.5"
            textAnchor="middle"
            fill="#FFFFFF"
            fontSize="13.5"
            fontWeight="800"
            fontFamily="system-ui, -apple-system, sans-serif"
          >
            Laz
          </text>
        </g>
      </svg>
    </div>
  );
}

/* ==================== 4 BOTTOM FEATURE PILLAR ICONS ==================== */

function CubeSyncIcon() {
  return (
    <svg viewBox="0 0 32 32" fill="none" className="h-7 w-7" aria-hidden="true">
      <path
        d="M16 3.5L27 9.8V22.2L16 28.5L5 22.2V9.8L16 3.5Z"
        stroke="currentColor"
        strokeWidth="1.9"
        strokeLinejoin="round"
      />
      <path d="M5 9.8L16 16L27 9.8" stroke="currentColor" strokeWidth="1.9" strokeLinejoin="round" />
      <path d="M16 16V28.5" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" />
    </svg>
  );
}

function MultiWarehouseIcon() {
  return (
    <svg viewBox="0 0 32 32" fill="none" className="h-7 w-7" aria-hidden="true">
      <path
        d="M4.5 13L16 5L27.5 13V26.5H4.5V13Z"
        stroke="currentColor"
        strokeWidth="1.9"
        strokeLinejoin="round"
      />
      <path d="M10.5 26.5V16.5H21.5V26.5" stroke="currentColor" strokeWidth="1.9" strokeLinejoin="round" />
      <path d="M10.5 20.5H21.5" stroke="currentColor" strokeWidth="1.7" />
    </svg>
  );
}

function ProfitChartIcon() {
  return (
    <svg viewBox="0 0 32 32" fill="none" className="h-7 w-7" aria-hidden="true">
      <path d="M5 26.5H27" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" />
      <path d="M9.5 26.5V19" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" />
      <path d="M16 26.5V14.5" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" />
      <path d="M22.5 26.5V9" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" />
      <path
        d="M19.5 11.5L22.5 8.2L25.5 11.5"
        stroke="currentColor"
        strokeWidth="1.9"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

function ShieldVerifiedIcon() {
  return (
    <svg viewBox="0 0 32 32" fill="none" className="h-7 w-7" aria-hidden="true">
      <path
        d="M16 4L25.5 8V15.4C25.5 21.3 21.5 26.3 16 28.2C10.5 26.3 6.5 21.3 6.5 15.4V8L16 4Z"
        stroke="currentColor"
        strokeWidth="1.9"
        strokeLinejoin="round"
      />
      <path
        d="M12 16.2L14.8 19L20.5 13.3"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}
