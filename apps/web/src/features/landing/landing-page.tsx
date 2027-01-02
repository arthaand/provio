"use client";

import {
  ArrowRight,
  Bot,
  Check,
  Database,
  FileLock2,
  Handshake,
  KeyRound,
  LayoutDashboard,
  Link2,
  Lock,
  MessageSquare,
  RefreshCw,
  ScrollText,
  ShieldCheck,
  Sparkles,
  TrendingUp,
  UserCheck,
  Warehouse,
  type LucideIcon,
} from "lucide-react";
import Link from "next/link";
import { PRODUCTS, ProductTile, ProvioAppIcon, ProvioWordmark } from "@/components/brand/provio";
import { ShopeeBadge, ShopifyBadge, TikTokBadge, TokopediaBadge } from "@/components/ui/marketplace-icons";
import { LanguageSwitcher, useLocale } from "@/lib/i18n/locale-context";
import { cn } from "@/lib/utils/format";
import { SupportChatButton } from "@/components/support/support-chat";
import { AI_COPILOT_ENABLED } from "@/lib/feature-flags";
import { ADVANTAGES, AUDIENCES, FAQS } from "@/lib/seo/site";

// Copy for the landing page. Every capability listed here exists in the product today.
const COUNT_WORDS = ["nol", "satu", "dua", "tiga", "empat", "lima", "enam", "tujuh", "delapan", "sembilan"];
const PRODUCT_COUNT = COUNT_WORDS[PRODUCTS.length] ?? String(PRODUCTS.length);

const STEPS: { icon: LucideIcon; title: string; body: string }[] = [
  {
    icon: Link2,
    title: "Hubungkan channel",
    body: "Sambungkan toko dari berbagai marketplace. Katalog, stok, dan pesanan ditarik otomatis.",
  },
  {
    icon: Warehouse,
    title: "Kelola stok terpusat",
    body: "Setiap barang masuk, keluar, dan terjual tercatat di ledger yang tidak dapat diubah.",
  },
  {
    icon: RefreshCw,
    title: "Sinkron otomatis",
    body: "Perubahan stok dikirim ke semua marketplace tanpa input ulang di setiap toko.",
  },
  {
    icon: LayoutDashboard,
    title: "Pantau kinerja",
    body: "Lihat estimasi penghasilan, margin, dan performa per pesanan, produk, dan channel.",
  },
];

const SECURITY: { icon: LucideIcon; title: string; body: string }[] = [
  { icon: ScrollText, title: "Ledger append-only", body: "Mutasi stok tidak dapat diedit atau dihapus, hanya dikoreksi dengan entri baru." },
  { icon: UserCheck, title: "Kontrol akses berbasis peran", body: "Setiap pengguna hanya melihat dan mengubah modul sesuai perannya." },
  { icon: FileLock2, title: "Audit log", body: "Setiap perubahan penting tercatat lengkap dengan pelaku dan waktunya." },
  { icon: ShieldCheck, title: "Dual control", body: "Purchase Order wajib disetujui oleh pengguna selain pembuatnya." },
  { icon: Lock, title: "Kredensial terenkripsi", body: "Token marketplace disimpan dengan keamanan enkripsi." },
  { icon: KeyRound, title: "Masuk dengan Google", body: "Single sign-on dengan akun Google organisasi Anda." },
];

const NAV = [
  { href: "#produk", label: "Produk" },
  { href: "#ai-copilot", label: "AI Copilot" },
  { href: "#alur", label: "Alur Kerja" },
  { href: "#integrasi", label: "Integrasi" },
  { href: "#keamanan", label: "Keamanan" },
  { href: "#faq", label: "FAQ" },
  { href: "/pricing", label: "Harga" },
  { href: "/affiliate/login", label: "Affiliate Program" },
];

const glassCard =
  "rounded-[22px] border border-white/70 bg-white/60 shadow-[0_0_0_0.5px_rgba(0,0,0,0.05),0_12px_36px_rgba(0,0,0,0.08)] backdrop-blur-xl";

function PrimaryLink({ href, children, className }: { href: string; children: React.ReactNode; className?: string }) {
  return (
    <Link
      href={href}
      className={cn(
        "inline-flex h-11 items-center justify-center gap-2 rounded-xl bg-[#007AFF] px-5 text-[15px] font-semibold text-white",
        "shadow-[0_1px_2px_rgba(0,0,0,0.12),0_8px_20px_-6px_rgba(0,122,255,0.6),inset_0_1px_0_rgba(255,255,255,0.2)]",
        "transition hover:bg-[#0070EB] active:bg-[#0062CC]",
        className,
      )}
    >
      {children}
    </Link>
  );
}

function SecondaryLink({ href, children, className }: { href: string; children: React.ReactNode; className?: string }) {
  return (
    <Link
      href={href}
      className={cn(
        "inline-flex h-11 items-center justify-center gap-2 rounded-xl border border-black/[0.1] bg-white/70 px-5 text-[15px] font-semibold text-[#1D1D1F]",
        "shadow-xs backdrop-blur transition hover:bg-white",
        className,
      )}
    >
      {children}
    </Link>
  );
}

function SectionHeading({ eyebrow, title, body }: { eyebrow: string; title: string; body: string }) {
  return (
    <div className="mx-auto max-w-2xl text-center">
      <p className="text-[12px] font-semibold tracking-[0.16em] text-[#007AFF] uppercase">{eyebrow}</p>
      <h2 className="mt-2 text-[28px] leading-tight font-bold tracking-[-0.025em] text-[#1D1D1F] sm:text-[36px]">
        {title}
      </h2>
      <p className="mt-3 text-[15px] leading-relaxed text-[#6E6E73] sm:text-[16px]">{body}</p>
    </div>
  );
}

/** Illustrative macOS window with a dashboard skeleton (no real or invented figures). */
function ProductWindow() {
  const { t } = useLocale();
  const bars = [38, 52, 44, 66, 58, 74, 62, 81, 70, 88, 79, 92];
  return (
    <div className="relative">
      <div className="absolute -inset-6 -z-10 rounded-[40px] bg-[radial-gradient(closest-side,rgba(0,122,255,0.22),transparent)] blur-2xl" />
      <div className="overflow-hidden rounded-[16px] border border-black/[0.08] bg-white/70 shadow-[0_30px_80px_-20px_rgba(15,30,80,0.35),0_0_0_0.5px_rgba(0,0,0,0.06)] backdrop-blur-2xl">
        {/* Title bar */}
        <div className="flex h-9 items-center gap-2 border-b border-black/[0.06] bg-white/60 px-3">
          <span className="h-3 w-3 rounded-full bg-[#FF5F57]" />
          <span className="h-3 w-3 rounded-full bg-[#FEBC2E]" />
          <span className="h-3 w-3 rounded-full bg-[#28C840]" />
          <span className="ml-3 truncate text-[12px] font-semibold text-black/55">PROViO Inventory — Inventory Overview</span>
        </div>
        <div className="flex">
          {/* Sidebar */}
          <div className="hidden w-[150px] shrink-0 space-y-1.5 border-r border-black/[0.06] bg-[#F6F6F8]/70 p-3 sm:block">
            {["Dashboard", "Master SKU", "Stock", "Orders", "Sync"].map((item, i) => (
              <div
                key={item}
                className={cn(
                  "flex h-6 items-center gap-2 rounded-md px-2 text-[11px]",
                  i === 0 ? "bg-black/[0.07] font-semibold text-[#1D1D1F]" : "text-black/55",
                )}
              >
                <span className="h-2.5 w-2.5 rounded-[3px] bg-[#007AFF]/70" />
                {item}
              </div>
            ))}
          </div>
          {/* Content */}
          <div className="min-w-0 flex-1 space-y-3 p-4">
            <div className="grid grid-cols-3 gap-2.5">
              {[
                [t("Stok tersedia", "Available stock"), "bg-[#007AFF]"],
                [t("Pesanan", "Orders"), "bg-[#34C759]"],
                [t("Tersinkron", "Synced"), "bg-[#AF52DE]"],
              ].map(([label, color]) => (
                <div key={label} className="rounded-xl border border-black/[0.05] bg-white p-2.5">
                  <span className={cn("block h-5 w-5 rounded-md", color)} />
                  <p className="mt-2 text-[10px] text-black/45">{label}</p>
                  <span className="mt-1 block h-2.5 w-3/4 rounded-full bg-black/[0.1]" />
                </div>
              ))}
            </div>
            <div className="rounded-xl border border-black/[0.05] bg-white p-3">
              <div className="flex items-center justify-between">
                <span className="h-2.5 w-24 rounded-full bg-black/[0.12]" />
                <span className="h-2.5 w-10 rounded-full bg-black/[0.08]" />
              </div>
              <div className="mt-3 flex h-24 items-end gap-1.5">
                {bars.map((h, i) => (
                  <span
                    key={i}
                    className="flex-1 rounded-t-[4px] bg-gradient-to-t from-[#007AFF] to-[#5AC8FA]"
                    style={{ height: `${h}%`, opacity: 0.55 + i * 0.035 }}
                  />
                ))}
              </div>
            </div>
            <div className="space-y-1.5 rounded-xl border border-black/[0.05] bg-white p-3">
              {[0, 1, 2].map((r) => (
                <div key={r} className="flex items-center gap-2">
                  <span className="h-5 w-5 rounded-md bg-black/[0.06]" />
                  <span className="h-2 flex-1 rounded-full bg-black/[0.08]" />
                  <span className="h-4 w-12 rounded-full bg-[#34C759]/20" />
                </div>
              ))}
            </div>
          </div>
        </div>
      </div>
      {/* Floating product icons */}
      <div className="absolute -bottom-6 left-1/2 flex -translate-x-1/2 gap-2 sm:gap-3 rounded-[20px] border border-white/70 bg-white/45 p-2.5 shadow-[0_12px_30px_rgba(0,0,0,0.12)] backdrop-blur-2xl">
        {PRODUCTS.map((p) => (
          <ProductTile key={p.name} product={p} className="h-10 w-10 sm:h-11 sm:w-11" />
        ))}
      </div>
    </div>
  );
}

export function LandingPage({ signedIn }: { signedIn: boolean }) {
  const { locale, t } = useLocale();
  const isEN = locale === "en";
  const primary = signedIn
    ? { href: "/dashboard", label: t("Buka Dashboard", "Open Dashboard") }
    : { href: "/login", label: t("Masuk ke PROViO", "Sign In to PROViO") };
  const year = new Date().getFullYear();

  const navItems = isEN
    ? [
        { href: "#produk", label: "Products" },
        { href: "#ai-copilot", label: "AI Copilot" },
        { href: "#alur", label: "Workflow" },
        { href: "#integrasi", label: "Integrations" },
        { href: "#keamanan", label: "Security" },
        { href: "#faq", label: "FAQ" },
        { href: "/pricing", label: "Pricing" },
        { href: "/affiliate/login", label: "Affiliate Program" },
      ]
    : NAV;

  const steps = isEN
    ? [
        {
          icon: Link2,
          title: "Connect channels",
          body: "Connect your stores from multiple marketplaces. Catalogs, stock, and orders sync automatically.",
        },
        {
          icon: Warehouse,
          title: "Centralize inventory",
          body: "Every stock receipt, deduction, and sale is recorded in an immutable ledger.",
        },
        {
          icon: RefreshCw,
          title: "Auto-sync stock",
          body: "Stock updates are pushed to all marketplaces without manual re-entry per store.",
        },
        {
          icon: LayoutDashboard,
          title: "Track performance",
          body: "Monitor net profit, margins, ads, and performance per order, product, and channel.",
        },
      ]
    : STEPS;

  const securityItems = isEN
    ? [
        { icon: ScrollText, title: "Append-only ledger", body: "Stock movements cannot be edited or deleted, only corrected with new entries." },
        { icon: UserCheck, title: "Role-based access control", body: "Each user only views and modifies modules permitted by their role." },
        { icon: FileLock2, title: "Audit log", body: "Every critical change is logged with actor identity and timestamp." },
        { icon: ShieldCheck, title: "Dual control", body: "Purchase Orders must be approved by someone other than the creator." },
        { icon: Lock, title: "Encrypted credentials", body: "Marketplace tokens are stored with encryption security." },
        { icon: KeyRound, title: "Sign in with Google", body: "Single sign-on using your organization's Google account." },
      ]
    : SECURITY;

  return (
    <div className="mac-wallpaper min-h-screen overflow-x-clip text-[#1D1D1F]">
      {/* Signed-in visitors can chat with the PROViO team from here too. */}
      {signedIn && <SupportChatButton floatingOnly />}
      {/* Navigation */}
      <header className="sticky top-0 z-40 border-b border-black/[0.06] bg-white/60 backdrop-blur-2xl backdrop-saturate-150">
        <nav className="mx-auto flex h-13 max-w-6xl items-center justify-between gap-1.5 px-2.5 sm:h-14 sm:gap-4 sm:px-6" aria-label={t("Navigasi utama", "Main navigation")}>
          <Link href="/" className="flex shrink-0 items-center gap-1.5 sm:gap-2" aria-label="PROViO">
            <ProvioAppIcon className="h-5 w-5 shrink-0 drop-shadow-none sm:h-7 sm:w-7" priority />
            <ProvioWordmark className="w-[58px] min-[390px]:w-[68px] sm:w-[92px]" />
          </Link>
          <div className="hidden items-center gap-5 text-[13.5px] font-medium text-black/60 lg:flex">
            {navItems.filter((n) => AI_COPILOT_ENABLED || n.href !== "#ai-copilot").map((n) =>
              n.href.startsWith("/") ? (
                <Link key={n.href} href={n.href} className="whitespace-nowrap transition hover:text-[#007AFF]">
                  {n.label}
                </Link>
              ) : (
                <a key={n.href} href={n.href} className="whitespace-nowrap transition hover:text-[#1D1D1F]">
                  {n.label}
                </a>
              ),
            )}
          </div>
          <div className="flex shrink-0 items-center gap-1 min-[390px]:gap-1.5 sm:gap-2">
            <Link
              href="/affiliate/login"
              className="inline-flex h-7 shrink-0 items-center gap-1 whitespace-nowrap rounded-full border border-blue-200/90 bg-blue-50/95 px-2 text-[10px] leading-none font-semibold tracking-[-0.01em] text-[#1342A3] shadow-[0_1px_2px_rgba(19,66,163,0.06)] transition active:scale-[0.99] hover:border-blue-300 hover:bg-blue-100 min-[400px]:px-2.5 min-[400px]:text-[10.5px] sm:h-8 sm:gap-1.5 sm:px-3 sm:text-[12px] lg:hidden"
            >
              <Handshake className="hidden h-3 w-3 shrink-0 min-[410px]:block sm:h-3.5 sm:w-3.5" />
              <span className="leading-none">Affiliate Program</span>
            </Link>
            <LanguageSwitcher className="h-7 shrink-0 text-[10px] [&>svg]:hidden sm:h-8 sm:text-[11px] sm:[&>svg]:block [&_button]:h-[22px] [&_button]:gap-0.5 [&_button]:px-1 [&_button]:py-0 min-[390px]:[&_button]:px-1.5 sm:[&_button]:h-6 sm:[&_button]:gap-1 sm:[&_button]:px-2" />
            {!signedIn && (
              <Link
                href="/register"
                className="hidden h-9 items-center whitespace-nowrap rounded-lg px-3 text-[14px] font-semibold text-[#1D1D1F] transition hover:bg-black/[0.05] md:inline-flex"
              >
                {t("Daftar", "Sign Up")}
              </Link>
            )}
            <Link
              href={primary.href}
              className="inline-flex h-7 shrink-0 items-center gap-1 whitespace-nowrap rounded-lg bg-[#007AFF] px-2.5 text-[11.5px] leading-none font-semibold text-white shadow-xs transition hover:bg-[#0070EB] sm:h-9 sm:gap-1.5 sm:px-3.5 sm:text-[14px]"
            >
              <span>
                {signedIn ? (
                  <>
                    <span className="sm:hidden">Dashboard</span>
                    <span className="hidden sm:inline">{t("Buka Dashboard", "Open Dashboard")}</span>
                  </>
                ) : (
                  t("Masuk", "Sign In")
                )}
              </span>
              <ArrowRight className="hidden h-3.5 w-3.5 shrink-0 min-[410px]:block sm:h-4 sm:w-4" />
            </Link>
          </div>
        </nav>
      </header>

      <main>
        {/* Hero */}
        <section className="mx-auto grid max-w-6xl items-center gap-14 px-4 pt-14 pb-20 sm:px-6 sm:pt-20 lg:grid-cols-[1.05fr_1fr] lg:gap-12 lg:pt-24">
          <div className="text-center lg:text-left">
            <p className="inline-flex items-center gap-2 rounded-full border border-white/70 bg-white/60 px-3 py-1 text-[12px] font-semibold tracking-[0.12em] text-black/55 uppercase shadow-xs backdrop-blur">
              <span className="h-1.5 w-1.5 rounded-full bg-[#34C759]" />
              PROViO Business Solutions
            </p>
            <h1 className="mt-5 text-[38px] leading-[1.06] font-bold tracking-[-0.035em] text-[#1D1D1F] sm:text-[52px] lg:text-[58px]">
              {isEN ? (
                <>
                  Omnichannel software for inventory, orders, and profit in{" "}
                  <span className="bg-gradient-to-r from-[#007AFF] via-[#5856D6] to-[#AF52DE] bg-clip-text text-transparent">
                    one platform
                  </span>
                  .
                </>
              ) : (
                <>
                  Software omnichannel untuk stok, pesanan, dan profit dalam{" "}
                  <span className="bg-gradient-to-r from-[#007AFF] via-[#5856D6] to-[#AF52DE] bg-clip-text text-transparent">
                    satu platform
                  </span>
                  .
                </>
              )}
            </h1>
            <p className="mx-auto mt-5 max-w-xl text-[16px] leading-relaxed text-[#6E6E73] sm:text-[18px] lg:mx-0">
              {t(
                "PROViO adalah aplikasi manajemen marketplace dan retail Indonesia: stok, pesanan, pembelian, dan laba rugi dari Shopee, TikTok Shop, Tokopedia, Shopify, dan toko offline tersinkron otomatis, tercatat rapi, dan siap diaudit.",
                "PROViO is an Indonesian marketplace and retail management app: inventory, orders, purchasing, and profit & loss from Shopee, TikTok Shop, Tokopedia, Shopify, and offline stores, auto-synced, cleanly recorded, and audit-ready.",
              )}
            </p>
            <div className="mt-8 flex flex-col items-center justify-center gap-3 sm:flex-row lg:justify-start">
              <PrimaryLink href={primary.href} className="w-full sm:w-auto">
                {primary.label}
                <ArrowRight className="h-4 w-4" />
              </PrimaryLink>
              <SecondaryLink href="#produk" className="w-full sm:w-auto">
                {t("Jelajahi Produk", "Explore Products")}
              </SecondaryLink>
            </div>
            <p className="mt-6 text-[13px] text-black/45">
              {t("Terintegrasi dengan Shopee, TikTok Shop, Tokopedia & Shopify · Gratis 1.500 pesanan/bulan", "Integrated with Shopee, TikTok Shop, Tokopedia & Shopify · Free 1,500 orders/month")}
            </p>
          </div>
          <div className="mx-auto w-full max-w-[560px] pb-6">
            <ProductWindow />
          </div>
        </section>

        {/* Mobile Dashboard Preview Showcase */}
        <section className="px-4 py-10 sm:px-6 sm:py-16">
          <div className={cn(glassCard, "mx-auto grid max-w-6xl items-center gap-10 overflow-hidden p-6 sm:p-10 lg:grid-cols-[1.1fr_0.9fr] lg:gap-14")}>
            <div>
              <div className="flex flex-wrap items-center gap-2">
                <p className="inline-flex items-center gap-2 rounded-full border border-[#007AFF]/20 bg-[#EBF4FF] px-3 py-1 text-[11px] font-semibold tracking-[0.12em] text-[#007AFF] uppercase">
                  <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                  {t("Mobile View · Real-Time Profit", "Mobile View · Real-Time Profit")}
                </p>
                <span className="provio-attention-badge inline-flex items-center gap-1.5 rounded-full bg-gradient-to-r from-emerald-500 via-teal-500 to-emerald-500 px-3.5 py-1 text-[12px] font-bold text-white shadow-[0_6px_16px_-6px_rgba(16,185,129,0.7)]">
                  <Sparkles className="provio-attention-icon h-3.5 w-3.5 text-white" aria-hidden="true" />
                  {t("Gratis 1.500 pesanan/bulan", "Free 1,500 orders/month")}
                </span>
              </div>
              <h2 className="mt-4 text-[28px] leading-[1.12] font-bold tracking-[-0.03em] text-[#1D1D1F] sm:text-[36px]">
                {t(
                  "Pantau profit bisnis real-time langsung dari HP Anda",
                  "Monitor real-time business profit straight from your phone",
                )}
              </h2>
              <p className="mt-3 max-w-xl text-[15px] leading-relaxed text-[#6E6E73]">
                {t(
                  "Semua metrik utama — Omzet Bersih, Laba Bersih, Pesanan, Biaya Iklan + PPN 11%, grafik tren harian, sampai transaksi profit produk — dirancang nyaman dan cepat di layar ponsel. Mulai langsung dengan kuota Gratis 1.500 pesanan/bulan.",
                  "All key metrics — Net Revenue, Net Profit, Orders, Ad Spend + 11% VAT, daily trend chart, and live product profit transactions — designed crisp and fast for mobile screens. Start right away with Free 1,500 orders/month.",
                )}
              </p>
              <ul className="mt-6 grid grid-cols-1 gap-2.5 text-[14px] text-[#3A3A3C] sm:grid-cols-2">
                {[
                  t("Gratis 1.500 pesanan/bulan", "Free 1,500 orders/month"),
                  t("Omzet & Laba Bersih real-time", "Real-time Revenue & Net Profit"),
                  t("Biaya iklan + PPN 11% otomatis", "Ad spend + 11% VAT automatically"),
                  t("Grafik tren harian interaktif", "Interactive daily trend chart"),
                  t("Switch toko & periode 1 tap", "1-tap store & period switcher"),
                ].map((item) => (
                  <li key={item} className="flex items-center gap-2">
                    <span className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-emerald-100 text-[11px] font-bold text-emerald-700">
                      ✓
                    </span>
                    <span>{item}</span>
                  </li>
                ))}
              </ul>
              <div className="mt-7 flex flex-wrap gap-3">
                <PrimaryLink href={primary.href}>
                  {primary.label}
                  <ArrowRight className="h-4 w-4" />
                </PrimaryLink>
                <SecondaryLink href="/pricing">
                  {t("Lihat Harga", "View Pricing")}
                </SecondaryLink>
              </div>
            </div>

            <div className="flex justify-center">
              <div className="relative w-full max-w-[290px] rounded-[40px] border-[7px] border-[#0F172A] bg-[#0F172A] p-1 shadow-[0_24px_60px_-15px_rgba(15,23,42,0.42)]">
                {/* Notch pill */}
                <div
                  aria-hidden="true"
                  className="mx-auto mb-1 h-4 w-24 rounded-b-xl bg-[#0F172A]"
                />
                <div className="overflow-hidden rounded-[30px] bg-white">
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img
                    src="/affiliate/promo-dashboard-mobile.png"
                    alt="PROViO Dashboard Mobile View — Real-Time Profit"
                    className="block h-auto w-full"
                  />
                </div>
              </div>
            </div>
          </div>
        </section>

        {/* Products */}
        <section id="produk" className="scroll-mt-20 px-4 py-20 sm:px-6">
          <SectionHeading
            eyebrow="Product Ecosystem"
            title={isEN ? `One ecosystem, ${PRODUCTS.length} products` : `Satu ekosistem, ${PRODUCT_COUNT} produk`}
            body={t(
              "Setiap produk fokus pada satu bagian bisnis Anda, dan semuanya berbagi data yang sama.",
              "Each product focuses on one part of your business, and all share the exact same data.",
            )}
          />
          <div className="mx-auto mt-12 grid max-w-6xl gap-5 md:grid-cols-2 lg:grid-cols-3">
            {PRODUCTS.map((p) => (
              <article key={p.name} className={cn(glassCard, "flex flex-col p-6")}>
                <ProductTile product={p} className="h-14 w-14" />
                <h3 className="mt-5 text-[20px] font-bold tracking-[-0.02em]">
                  <span className="text-black/35">PROViO</span> {p.name}
                </h3>
                <p className="mt-0.5 text-[14px] font-semibold text-[#3A3A3C]">{p.category}</p>
                <p className="mt-3 text-[14px] leading-relaxed text-[#6E6E73]">
                  {isEN ? p.descriptionEn : p.description}
                </p>
                <ul className="mt-5 space-y-2 border-t border-black/[0.06] pt-4">
                  {p.features.map((f) => (
                    <li key={f} className="flex items-center gap-2 text-[14px] text-[#1D1D1F]">
                      <span className="flex h-5 w-5 items-center justify-center rounded-full bg-[#007AFF]/10">
                        <Check className="h-3 w-3 text-[#007AFF]" strokeWidth={3} />
                      </span>
                      {f}
                    </li>
                  ))}
                </ul>
              </article>
            ))}
          </div>
        </section>

        {/* AI Copilot (hidden while the feature is off) */}
        {AI_COPILOT_ENABLED && (
        <section id="ai-copilot" className="scroll-mt-20 px-4 py-20 sm:px-6">
          <div className={cn(glassCard, "mx-auto grid max-w-6xl items-center gap-10 p-8 sm:p-10 lg:grid-cols-[1.05fr_0.95fr]")}>
            <div>
              <p className="inline-flex items-center gap-1.5 text-[12px] font-semibold tracking-[0.16em] text-[#5856D6] uppercase">
                <Sparkles className="h-3.5 w-3.5" />
                PROViO AI Copilot
              </p>
              <h2 className="mt-2 text-[26px] leading-tight font-bold tracking-[-0.025em] text-[#1D1D1F] sm:text-[34px]">
                {t(
                  "Asisten AI yang terhubung langsung ke seluruh data bisnis Anda",
                  "An AI assistant connected directly to all your business data",
                )}
              </h2>
              <p className="mt-3 text-[15px] leading-relaxed text-[#6E6E73]">
                {t(
                  "Tanyakan performa omset, margin profit, stok menipis, varian terlaris, hingga status Purchase Order dalam bahasa natural—didukung MCP & RAG yang membaca data real-time dari semua modul PROViO.",
                  "Ask about revenue performance, net profit margins, low-stock SKUs, best-selling variants, or Purchase Order status in natural language—powered by MCP & RAG across every PROViO module.",
                )}
              </p>
              <div className="mt-6 grid gap-3 sm:grid-cols-2">
                {[
                  {
                    icon: Database,
                    title: t("Terhubung ke Semua Modul", "Connected to All Modules"),
                    body: t(
                      "Commerce, Inventory, Procure, Insight, Growth, dan Finance dalam satu konteks.",
                      "Commerce, Inventory, Procure, Insight, Growth, and Finance in one context.",
                    ),
                  },
                  {
                    icon: TrendingUp,
                    title: t("Diagnosa & Rekomendasi", "Diagnosis & Recommendations"),
                    body: t(
                      "Bantu analisis penyebab omset turun, varian terlaris, dan prioritas restock.",
                      "Analyze revenue drops, top-performing variants, and restock priorities.",
                    ),
                  },
                  {
                    icon: MessageSquare,
                    title: t("Bilingual (ID & EN)", "Bilingual (ID & EN)"),
                    body: t(
                      "Mendukung percakapan Bahasa Indonesia dan English sesuai preferensi tim.",
                      "Supports both Indonesian and English conversations to match your team.",
                    ),
                  },
                  {
                    icon: Bot,
                    title: t("Jawaban Berbasis Data Aktual", "Grounded in Live Data"),
                    body: t(
                      "Mengambil angka langsung dari database bisnis Anda, bukan jawaban generik.",
                      "Queries actual figures from your business database instead of generic guesses.",
                    ),
                  },
                ].map((item) => {
                  const Icon = item.icon;
                  return (
                    <div key={item.title} className="rounded-2xl border border-white/80 bg-white/70 p-4 shadow-xs">
                      <div className="flex items-center gap-2.5">
                        <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-[#5856D6]/10 text-[#5856D6]">
                          <Icon className="h-4 w-4" />
                        </span>
                        <h3 className="text-[14px] font-semibold text-[#1D1D1F]">{item.title}</h3>
                      </div>
                      <p className="mt-2 text-[13px] leading-relaxed text-[#6E6E73]">{item.body}</p>
                    </div>
                  );
                })}
              </div>
            </div>

            <div className="rounded-2xl border border-black/[0.08] bg-white/80 p-5 shadow-[0_20px_50px_-18px_rgba(15,30,80,0.25)] backdrop-blur-xl">
              <div className="flex items-center justify-between border-b border-black/[0.06] pb-3">
                <div className="flex items-center gap-2.5">
                  <span className="flex h-8 w-8 items-center justify-center rounded-xl bg-gradient-to-br from-[#007AFF] to-[#5856D6] text-white shadow-xs">
                    <Sparkles className="h-4 w-4" />
                  </span>
                  <div>
                    <p className="text-[13px] font-semibold text-[#1D1D1F]">PROViO AI Copilot</p>
                    <p className="text-[11px] text-[#34C759]">{t("Terhubung ke MCP & RAG", "Connected to MCP & RAG")}</p>
                  </div>
                </div>
                <span className="rounded-full border border-[#007AFF]/20 bg-[#007AFF]/10 px-2.5 py-0.5 text-[11px] font-semibold text-[#007AFF]">
                  ID / EN
                </span>
              </div>
              <div className="mt-4 space-y-3 text-[13px]">
                <div className="ml-auto max-w-[85%] rounded-2xl rounded-br-sm bg-[#007AFF] px-3.5 py-2.5 text-white shadow-xs">
                  {t(
                    "Cek status PO aktif, produk terlaris bulan ini, dan kenapa omset minggu ini berubah?",
                    "Check active PO status, top-selling products this month, and why revenue changed this week?",
                  )}
                </div>
                <div className="max-w-[92%] rounded-2xl rounded-bl-sm border border-black/[0.06] bg-[#F6F6F8] px-3.5 py-3 text-[#1D1D1F]">
                  <p className="font-semibold text-[#5856D6]">
                    {t("Ringkasan Lintas Modul (Live)", "Cross-Module Summary (Live)")}
                  </p>
                  <ul className="mt-2 space-y-1.5 text-[12.5px] leading-relaxed text-[#3A3A3C]">
                    <li>• <span className="font-medium text-[#1D1D1F]">Procure:</span> {t("Status & nilai total PO aktif terverifikasi", "Active PO status & total value verified")}</li>
                    <li>• <span className="font-medium text-[#1D1D1F]">SalesPro:</span> {t("Rincian SKU & variasi terlaris per periode", "Top-selling SKUs & variants by period")}</li>
                    <li>• <span className="font-medium text-[#1D1D1F]">Growth & Finance:</span> {t("Diagnosa faktor perubahan omset & profit", "Revenue variance & profit factor diagnosis")}</li>
                  </ul>
                </div>
              </div>
            </div>
          </div>
        </section>
        )}

        {/* How it works */}
        <section id="alur" className="scroll-mt-20 px-4 py-20 sm:px-6">
          <SectionHeading
            eyebrow={t("Alur Kerja", "Workflow")}
            title={t("Dari pesanan masuk hingga laporan profit", "From incoming orders to profit reports")}
            body={t(
              "Data mengalir otomatis antar channel dan modul, sehingga tim fokus pada keputusan, bukan input ulang.",
              "Data flows automatically across channels and modules so your team focuses on decisions, not manual entry.",
            )}
          />
          <ol className="mx-auto mt-12 grid max-w-6xl gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {steps.map((step, i) => {
              const Icon = step.icon;
              return (
                <li key={step.title} className={cn(glassCard, "relative p-5")}>
                  <span className="absolute top-5 right-5 text-[13px] font-bold text-black/20 tabular-nums">
                    0{i + 1}
                  </span>
                  <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-[#007AFF] text-white shadow-[0_6px_14px_-4px_rgba(0,122,255,0.6)]">
                    <Icon className="h-5 w-5" />
                  </span>
                  <h3 className="mt-4 text-[16px] font-semibold">{step.title}</h3>
                  <p className="mt-1.5 text-[14px] leading-relaxed text-[#6E6E73]">{step.body}</p>
                </li>
              );
            })}
          </ol>
        </section>

        {/* Integrations */}
        <section id="integrasi" className="scroll-mt-20 px-4 py-20 sm:px-6">
          <div className={cn(glassCard, "mx-auto max-w-6xl p-6 sm:p-10")}>
            <div className="text-center">
              <p className="text-[12px] font-semibold tracking-[0.16em] text-[#007AFF] uppercase">{t("Integrasi", "Integrations")}</p>
              <h2 className="mt-2 text-[26px] leading-tight font-bold tracking-[-0.025em] sm:text-[32px]">
                {t("Terhubung langsung dengan marketplace Anda", "Directly connected to your marketplaces")}
              </h2>
              <p className="mx-auto mt-3 max-w-2xl text-[15px] leading-relaxed text-[#6E6E73]">
                {t(
                  "Integrasi resmi Shopee Open Platform, TikTok Shop & Tokopedia Partner Center, dan Shopify untuk katalog, stok, pesanan, dan rincian penghasilan, dengan kredensial yang tersimpan terenkripsi.",
                  "Official Shopee Open Platform, TikTok Shop & Tokopedia Partner Center, and Shopify integrations for catalogs, stock, orders, and settlement breakdowns with encrypted credentials.",
                )}
              </p>
            </div>
            <div className="mt-8 grid grid-cols-2 gap-3 sm:grid-cols-4 sm:gap-4">
              {[
                { name: "Shopee", Badge: ShopeeBadge },
                { name: "TikTok Shop", Badge: TikTokBadge },
                { name: "Tokopedia", Badge: TokopediaBadge },
                { name: "Shopify", Badge: ShopifyBadge },
              ].map(({ name, Badge }) => (
                <div
                  key={name}
                  className="flex min-w-0 flex-col items-center rounded-2xl border border-white/80 bg-white/70 px-3 py-5 text-center shadow-xs transition hover:-translate-y-0.5 hover:shadow-md sm:px-4"
                >
                  <Badge className="h-12 w-12" />
                  <p className="mt-3 text-[15px] font-semibold">{name}</p>
                  <p className="mt-1 inline-flex items-center gap-1 text-[12px] font-medium text-[#34C759]">
                    <span className="h-1.5 w-1.5 rounded-full bg-[#34C759]" />
                    {t("Integrasi tersedia", "Available")}
                  </p>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* Why PROViO */}
        <section id="keunggulan" className="scroll-mt-20 px-4 py-20 sm:px-6">
          <SectionHeading
            eyebrow={t("Keunggulan PROViO", "Why PROViO")}
            title={t("Lebih dari sinkronisasi stok marketplace", "More than marketplace stock sync")}
            body={t(
              "Aplikasi integrasi marketplace biasanya berhenti di stok dan pesanan. PROViO meneruskan sampai pembelian, laba per pesanan, dan kontrol akses tim.",
              "Marketplace integration apps usually stop at stock and orders. PROViO carries on to purchasing, profit per order, and team access control.",
            )}
          />
          <div className="mx-auto mt-12 grid max-w-6xl gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {ADVANTAGES.map((a) => (
              <div key={a.title} className={cn(glassCard, "p-5")}>
                <h3 className="flex items-start gap-2 text-[15px] font-semibold">
                  <Check className="mt-0.5 h-4 w-4 shrink-0 text-[#007AFF]" strokeWidth={3} />
                  {isEN ? a.title_en : a.title}
                </h3>
                <p className="mt-1.5 text-[14px] leading-relaxed text-[#6E6E73]">{isEN ? a.body_en : a.body}</p>
              </div>
            ))}
          </div>
          <div className="mx-auto mt-10 grid max-w-6xl gap-4 md:grid-cols-3">
            {AUDIENCES.map((a) => (
              <article key={a.title} className={cn(glassCard, "p-6")}>
                <h3 className="text-[17px] font-bold tracking-[-0.01em]">{isEN ? a.title_en : a.title}</h3>
                <p className="mt-2 text-[14px] leading-relaxed text-[#6E6E73]">{isEN ? a.body_en : a.body}</p>
              </article>
            ))}
          </div>
          <p className="mx-auto mt-8 max-w-6xl text-center text-[14px] text-[#6E6E73]">
            {t("Bandingkan isi setiap paket di", "Compare what each plan includes on the")}{" "}
            <Link href="/pricing" className="font-semibold text-[#007AFF] hover:underline">
              {t("halaman harga", "pricing page")}
            </Link>
            .
          </p>
        </section>
        {/* Security */}
        <section id="keamanan" className="scroll-mt-20 px-4 py-20 sm:px-6">
          <SectionHeading
            eyebrow={t("Keamanan & Kontrol", "Security & Control")}
            title={t("Dirancang untuk data yang harus bisa dipertanggungjawabkan", "Built for accountable business data")}
            body={t(
              "Setiap angka stok dan setiap keputusan pembelian dapat ditelusuri kembali ke sumbernya.",
              "Every stock figure and every purchasing decision can be traced back to its source.",
            )}
          />
          <div className="mx-auto mt-12 grid max-w-6xl gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {securityItems.map((item) => {
              const Icon = item.icon;
              return (
                <div key={item.title} className={cn(glassCard, "flex gap-4 p-5")}>
                  <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-white/80 bg-white/70 text-[#007AFF] shadow-xs">
                    <Icon className="h-5 w-5" />
                  </span>
                  <div>
                    <h3 className="text-[15px] font-semibold">{item.title}</h3>
                    <p className="mt-1 text-[14px] leading-relaxed text-[#6E6E73]">{item.body}</p>
                  </div>
                </div>
              );
            })}
          </div>
        </section>

        {/* FAQ: the same questions are published as FAQPage structured data. */}
        <section id="faq" className="scroll-mt-20 px-4 py-20 sm:px-6">
          <SectionHeading
            eyebrow="FAQ"
            title={t("Pertanyaan tentang software omnichannel PROViO", "Questions about the PROViO omnichannel software")}
            body={t(
              "Jawaban singkat untuk pertanyaan yang paling sering ditanyakan seller dan pemilik bisnis.",
              "Short answers to the questions sellers and business owners ask most.",
            )}
          />
          <div className="mx-auto mt-10 max-w-3xl space-y-3">
            {FAQS.map((f) => (
              <details key={f.q} className={cn(glassCard, "group p-5 [&_summary::-webkit-details-marker]:hidden")}>
                <summary className="flex cursor-pointer list-none items-start justify-between gap-4 text-[15px] font-semibold text-[#1D1D1F]">
                  <h3>{isEN ? f.q_en : f.q}</h3>
                  <span aria-hidden="true" className="mt-0.5 text-[18px] leading-none text-[#007AFF] transition group-open:rotate-45">+</span>
                </summary>
                <p className="mt-3 text-[14px] leading-relaxed text-[#6E6E73]">{isEN ? f.a_en : f.a}</p>
              </details>
            ))}
          </div>
        </section>
        {/* Closing call to action */}
        <section className="px-4 pt-8 pb-20 sm:px-6">
          <div className="relative mx-auto max-w-6xl overflow-hidden rounded-[28px] bg-gradient-to-br from-[#007AFF] via-[#3B5BDB] to-[#6E3BD8] px-6 py-14 text-center text-white shadow-[0_30px_70px_-25px_rgba(30,60,180,0.6)] sm:px-12">
            <div className="pointer-events-none absolute -top-24 -right-16 h-64 w-64 rounded-full bg-white/15 blur-3xl" />
            <div className="pointer-events-none absolute -bottom-24 -left-16 h-64 w-64 rounded-full bg-white/10 blur-3xl" />
            <h2 className="relative text-[28px] leading-tight font-bold tracking-[-0.025em] sm:text-[38px]">
              {t("Siap menyatukan operasional bisnis Anda?", "Ready to unify your business operations?")}
            </h2>
            <p className="relative mx-auto mt-3 max-w-xl text-[15px] text-white/80 sm:text-[17px]">
              {t(
                "Masuk dengan akun Anda atau daftar menggunakan Google untuk mulai memakai PROViO.",
                "Sign in with your account or register with Google to start using PROViO.",
              )}
            </p>
            <div className="relative mt-8 flex flex-col items-center justify-center gap-3 sm:flex-row">
              <Link
                href={primary.href}
                className="inline-flex h-11 w-full items-center justify-center gap-2 rounded-xl bg-white px-6 text-[15px] font-semibold text-[#0050C8] shadow-sm transition hover:bg-white/90 sm:w-auto"
              >
                {primary.label}
                <ArrowRight className="h-4 w-4" />
              </Link>
              {!signedIn && (
                <Link
                  href="/register"
                  className="inline-flex h-11 w-full items-center justify-center rounded-xl border border-white/40 bg-white/10 px-6 text-[15px] font-semibold text-white backdrop-blur transition hover:bg-white/20 sm:w-auto"
                >
                  {t("Daftar dengan Google", "Sign up with Google")}
                </Link>
              )}
            </div>
          </div>
        </section>
      </main>

      <footer className="border-t border-black/[0.06] bg-white/40 backdrop-blur">
        <div className="mx-auto flex max-w-6xl flex-col items-center justify-between gap-4 px-4 py-8 text-[13px] text-black/50 sm:flex-row sm:px-6">
          <div className="flex flex-wrap items-center justify-center gap-2.5 text-center sm:justify-start sm:text-left">
            <ProvioAppIcon className="h-5 w-5 drop-shadow-none" />
            <span>
              © {year} PROViO Business Solutions · Business Technology Platform
            </span>
            <a
              href="https://dayone.co.id/"
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-1.5 rounded-full border border-black/[0.08] bg-white/80 px-3 py-1 text-[12px] font-medium text-[#6E6E73] shadow-xs backdrop-blur transition hover:border-[#007AFF]/30 hover:bg-white hover:shadow-sm"
            >
              <span>Powered by</span>
              <span className="bg-gradient-to-r from-[#007AFF] via-[#5856D6] to-[#AF52DE] bg-clip-text font-semibold tracking-tight text-transparent">
                dayone.co.id
              </span>
            </a>
          </div>
          <div className="flex flex-wrap items-center justify-center gap-5">
            {navItems.filter((n) => AI_COPILOT_ENABLED || n.href !== "#ai-copilot").map((n) =>
              n.href.startsWith("/") ? (
                <Link key={n.href} href={n.href} className="whitespace-nowrap hover:text-[#007AFF]">
                  {n.label}
                </Link>
              ) : (
                <a key={n.href} href={n.href} className="whitespace-nowrap hover:text-[#1D1D1F]">
                  {n.label}
                </a>
              ),
            )}
            <Link href="/privacy" className="whitespace-nowrap hover:text-[#007AFF]">
              {t("Kebijakan Privasi", "Privacy Policy")}
            </Link>
            <Link href="/terms" className="whitespace-nowrap hover:text-[#007AFF]">
              {t("Syarat & Ketentuan", "Terms of Service")}
            </Link>
            <Link href="/login" className="font-semibold text-[#007AFF] hover:underline">
              {t("Masuk", "Sign In")}
            </Link>
          </div>
        </div>
      </footer>
    </div>
  );
}
