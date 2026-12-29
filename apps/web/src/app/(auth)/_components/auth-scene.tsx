"use client";

import Link from "next/link";
import { Handshake, Tag } from "lucide-react";
import { PRODUCTS, ProductTile, ProvioAppIcon, ProvioWordmark } from "@/components/brand/provio";
import { LanguageSwitcher } from "@/lib/i18n/locale-context";
import { MenuBarClock } from "./lock-clock";

/** Centered brand block shown at the top of every auth card. */
export function ProvioBrandHeader({
  title,
  subtitle,
  showIcon = true,
}: {
  title: string;
  subtitle: string;
  /** The login card omits the symbol; the brand panel beside it already shows the logo. */
  showIcon?: boolean;
}) {
  return (
    <div className="flex flex-col items-center text-center">
      {showIcon && <ProvioAppIcon className="mb-3 h-14 w-14" priority />}
      <h1 className="text-[21px] leading-tight font-semibold tracking-[-0.02em] text-[#1D1D1F]">{title}</h1>
      <p className="mt-1.5 max-w-[340px] text-[13px] leading-relaxed text-[#6E6E73]">{subtitle}</p>
    </div>
  );
}

/** macOS menu bar: brand on the left, date and time on the right. */
function MenuBar() {
  return (
    <div className="mac-toolbar fixed inset-x-0 top-0 z-20 flex h-7 items-center justify-between border-b border-black/[0.06] px-4 text-[12.5px] text-[#1D1D1F]">
      <div className="flex items-center gap-4">
        <Link
          href="/"
          className="inline-flex items-center gap-1.5 font-bold transition hover:opacity-80"
          aria-label="Kembali ke beranda PROViO"
        >
          <ProvioAppIcon className="h-3.5 w-3.5 drop-shadow-none" />
          PROViO
        </Link>
        <span className="hidden font-medium text-black/60 sm:inline">Business Solutions</span>
        {PRODUCTS.map((p) => (
          <span key={p.name} className="hidden text-black/45 md:inline">
            {p.name}
          </span>
        ))}
      </div>
      <div className="flex items-center gap-2 sm:gap-3">
        <Link
          href="/pricing"
          className="inline-flex h-5 items-center gap-1 rounded-full border border-slate-200/90 bg-white/80 px-2 text-[10.5px] font-semibold text-slate-700 transition hover:border-blue-300 hover:bg-blue-50 hover:text-[#1342A3]"
        >
          <Tag className="h-3 w-3 shrink-0" />
          <span>Harga</span>
        </Link>
        <Link
          href="/affiliate/login"
          className="inline-flex h-5 items-center gap-1 rounded-full border border-blue-200/80 bg-blue-50/90 px-2 text-[10.5px] font-semibold text-[#1342A3] transition hover:border-blue-300 hover:bg-blue-100"
        >
          <Handshake className="h-3 w-3 shrink-0" />
          <span>Affiliate Program</span>
        </Link>
        <LanguageSwitcher className="h-5 text-[10px]" />
        <span className="font-medium">
          <MenuBarClock />
        </span>
      </div>
    </div>
  );
}

/** Full brand statement for the desktop column beside the login form. */
function BrandBlock() {
  return (
    <Link href="/" className="group inline-flex items-center gap-4 transition hover:opacity-90" aria-label="Kembali ke beranda PROViO">
      <ProvioAppIcon className="h-[72px] w-[72px] transition-transform group-hover:scale-105" priority />
      <div className="min-w-0">
        <p className="text-[11px] font-semibold tracking-[0.2em] text-black/45 uppercase">PROVIO Business Solutions</p>
        <h2 className="mt-1.5">
          <ProvioWordmark className="w-[190px] sm:w-[220px]" />
        </h2>
        <p className="mt-2 text-[15px] font-medium text-[#3A3A3C] sm:text-[16px]">Business Technology Platform</p>
      </div>
    </Link>
  );
}

/** Compact, centered brand shown above the login card on phones and tablets. */
function BrandBlockCompact() {
  return (
    <div className="flex flex-col items-center text-center">
      <Link href="/" className="flex items-center gap-2.5 transition hover:opacity-85" aria-label="Kembali ke beranda PROViO">
        <ProvioAppIcon className="h-10 w-10" priority />
        <ProvioWordmark className="w-[132px]" />
      </Link>
      <p className="mt-2 text-[13px] font-medium text-[#3A3A3C]">Business Technology Platform</p>
      <p className="mt-0.5 text-[10px] font-semibold tracking-[0.18em] text-black/40 uppercase">
        PROVIO Business Solutions
      </p>
    </div>
  );
}

/** The PROViO products. Compact on phones (features as text), pills from `sm` up. */
function EcosystemList() {
  return (
    <div>
      <h3 className="text-center text-[11px] font-semibold tracking-[0.12em] text-black/45 uppercase lg:text-left">
        Product Ecosystem
      </h3>
      <ul className="mt-3 space-y-2 sm:space-y-2.5">
        {PRODUCTS.map((p) => (
          <li
            key={p.name}
            className="flex items-start gap-3 rounded-2xl border border-white/70 bg-white/55 p-3 shadow-[0_0_0_0.5px_rgba(0,0,0,0.05),0_6px_20px_rgba(0,0,0,0.06)] backdrop-blur-xl sm:gap-3.5 sm:p-3.5"
          >
            <ProductTile product={p} className="h-10 w-10 sm:h-11 sm:w-11" />
            <div className="min-w-0 flex-1">
              <p className="text-[14px] leading-tight font-semibold text-[#1D1D1F] sm:text-[15px]">
                <span className="text-black/40">PROViO</span> {p.name}
              </p>
              <p className="mt-0.5 text-[12px] font-medium text-[#3A3A3C] sm:text-[12.5px]">{p.category}</p>
              <p className="mt-1 text-[11.5px] leading-snug text-black/50 sm:hidden">{p.features.join(" · ")}</p>
              <p className="mt-1.5 hidden flex-wrap gap-1 sm:flex">
                {p.features.map((f) => (
                  <span
                    key={f}
                    className="rounded-full border border-black/[0.06] bg-white/70 px-2 py-0.5 text-[11px] text-[#3A3A3C]"
                  >
                    {f}
                  </span>
                ))}
              </p>
            </div>
          </li>
        ))}
      </ul>
    </div>
  );
}

function ProductDock() {
  return (
    <div className="rounded-[20px] border border-white/60 bg-white/40 px-3 pt-2.5 pb-2 shadow-[0_10px_30px_rgba(0,0,0,0.12)] backdrop-blur-2xl">
      <ul className="grid grid-cols-3 gap-x-4 gap-y-3 sm:flex sm:items-end" aria-label="Produk PROViO">
        {PRODUCTS.map((p) => (
          <li key={p.name} className="group flex w-[72px] flex-col items-center" title={`${p.name} · ${p.category}`}>
            <ProductTile
              product={p}
              className="h-12 w-12 transition-transform duration-200 group-hover:-translate-y-1.5 group-hover:scale-110"
            />
            <span className="mt-1.5 text-[11px] leading-none font-semibold text-[#1D1D1F]/85">{p.name}</span>
            <span className="mt-0.5 text-[10px] leading-none text-black/45">{p.short}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}

const cardCls =
  "w-full max-w-[400px] rounded-[22px] border border-white/70 bg-white/72 p-5 shadow-[0_0_0_0.5px_rgba(0,0,0,0.08),0_24px_60px_rgba(0,0,0,0.18)] backdrop-blur-2xl sm:px-8 sm:py-7";

const footer = (
  <p className="px-4 text-center text-[11px] leading-relaxed text-black/40">
    © {new Date().getFullYear()} PROVIO Business Solutions
    <span className="hidden sm:inline"> · </span>
    <br className="sm:hidden" />
    Business Technology Platform
  </p>
);

/**
 * macOS-style scene for the auth pages: wallpaper, menu bar and a frosted card for the form.
 * With `showcase` (the login page) the PROViO product ecosystem is shown beside the card;
 * otherwise a dock with the products sits below it.
 */
export function AuthScene({
  children,
  label,
  showcase = false,
}: {
  children: React.ReactNode;
  label: string;
  showcase?: boolean;
}) {
  if (showcase) {
    return (
      <main className="mac-wallpaper relative flex min-h-screen flex-col overflow-x-hidden">
        <MenuBar />
        {/* Phones / tablets: brand, login card, products. Desktop: brand + products | card. */}
        <div className="mx-auto grid w-full max-w-6xl flex-1 items-center gap-6 px-4 pt-11 pb-6 sm:gap-8 sm:px-8 sm:pt-14 lg:grid-cols-[minmax(0,1fr)_400px] lg:gap-14 lg:px-10 lg:pt-12">
          <div className="order-1 lg:hidden">
            <BrandBlockCompact />
          </div>
          <div className="order-3 mx-auto w-full max-w-[400px] sm:max-w-xl lg:order-1 lg:mx-0 lg:max-w-none">
            <div className="mb-8 hidden lg:block">
              <BrandBlock />
            </div>
            <EcosystemList />
          </div>
          <section aria-label={label} className="order-2 flex justify-center">
            <div className={cardCls}>{children}</div>
          </section>
        </div>
        <div className="pb-[max(1rem,env(safe-area-inset-bottom))]">{footer}</div>
      </main>
    );
  }

  return (
    <main className="mac-wallpaper relative flex min-h-screen flex-col items-center overflow-x-hidden px-4 pt-12 pb-5">
      <MenuBar />
      <section aria-label={label} className="flex w-full flex-1 items-center justify-center py-5">
        <div className={cardCls}>{children}</div>
      </section>
      <ProductDock />
      <div className="mt-3">{footer}</div>
    </main>
  );
}
