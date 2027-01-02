"use client";

import Link from "next/link";
import { useState } from "react";
import { ArrowRight, Check, Coins, Crown, Handshake, History, ShoppingBag, Sparkles, Store, Users } from "lucide-react";
import { ProvioAppIcon } from "@/components/brand/provio";
import { AI_COPILOT_ENABLED } from "@/lib/feature-flags";

type PlanItem = {
  code: string;
  name: string;
  tagline: string;
  priceMonthly: number;
  users: number;
  stores: number;
  orders: string;
  retention: string;
  features: string[];
  highlighted?: boolean;
  badge?: string;
  enterprise?: boolean;
};

const PLANS: PlanItem[] = [
  {
    code: "FREE",
    name: "Free",
    tagline: "Untuk mulai merapikan operasional 1 toko.",
    priceMonthly: 0,
    users: 1,
    stores: 1,
    orders: "1.500 pesanan/bln",
    retention: "Riwayat data disimpan 2 bulan",
    features: [
      "Inventori",
      "Commerce & pesanan",
      "Finance (laba rugi)",
    ],
  },
  {
    code: "STARTER",
    name: "Starter",
    tagline: "Cocok untuk seller bertumbuh dengan tim kecil.",
    priceMonthly: 99_000,
    users: 3,
    stores: 2,
    orders: "2.500 pesanan/bln",
    retention: "Riwayat data disimpan 6 bulan",
    features: [
      "Inventori",
      "Commerce & pesanan",
      "Procure (pembelian)",
      "Finance (laba rugi)",
    ],
  },
  {
    code: "GROWTH",
    name: "Growth",
    tagline: "Paling populer untuk skala multi-toko & iklan aktif.",
    priceMonthly: 179_000,
    users: 10,
    stores: 5,
    orders: "5.000 pesanan/bln",
    retention: "Riwayat data disimpan 1 tahun",
    highlighted: true,
    badge: "Terpopuler",
    features: [
      "Inventori",
      "Commerce & pesanan",
      "Procure (pembelian)",
      "Growth (iklan & promo)",
      "Finance (laba rugi)",
    ],
  },
  {
    code: "ENTERPRISE",
    name: "Enterprise",
    tagline: AI_COPILOT_ENABLED ? "Kontrol penuh, riwayat panjang & AI Copilot." : "Kontrol penuh & riwayat data panjang.",
    priceMonthly: 349_000,
    users: 20,
    stores: 10,
    orders: "10.000 pesanan/bln",
    retention: "Riwayat data disimpan 2 tahun",
    enterprise: true,
    badge: AI_COPILOT_ENABLED ? "AI Copilot" : undefined,
    features: [
      "Inventori",
      "Commerce & pesanan",
      "Procure (pembelian)",
      "Insight analitik",
      "Growth (iklan & promo)",
      "Finance (laba rugi)",
      "Email Business Performance Summary",
      ...(AI_COPILOT_ENABLED ? ["AI Copilot"] : []),
    ],
  },
];

const TOPUP_PACKAGES = [
  {
    code: "TOPUP_50K",
    name: "Paket 50K",
    desc: "Kuota 1.000 pesanan",
    orders: 1_000,
    price: 50_000,
    unitLabel: "Rp 50 / pesanan",
  },
  {
    code: "TOPUP_100K",
    name: "Paket 100K",
    desc: "Kuota 2.000 pesanan",
    orders: 2_000,
    price: 100_000,
    unitLabel: "Rp 50 / pesanan",
  },
  {
    code: "TOPUP_200K",
    name: "Paket 200K",
    desc: "Kuota 5.000 pesanan",
    orders: 5_000,
    price: 200_000,
    unitLabel: "Rp 40 / pesanan",
    badge: "Hemat 20%",
    best: true,
  },
];

function formatIDR(amount: number): string {
  if (amount <= 0) return "Rp 0";
  return new Intl.NumberFormat("id-ID", {
    style: "currency",
    currency: "IDR",
    maximumFractionDigits: 0,
  }).format(amount);
}

export default function PricingPage() {
  const [billing, setBilling] = useState<"monthly" | "yearly">("monthly");

  return (
    <div className="relative min-h-screen overflow-hidden bg-white text-slate-900">
      {/* Subtle ambient background */}
      <div className="pointer-events-none absolute -left-40 -top-40 h-[30rem] w-[30rem] rounded-full bg-blue-100/70 blur-3xl" />
      <div className="pointer-events-none absolute -right-40 top-20 h-[28rem] w-[28rem] rounded-full bg-indigo-100/60 blur-3xl" />

      {/* Top Nav */}
      <header className="sticky top-0 z-20 border-b border-slate-200/80 bg-white/90 backdrop-blur-md">
        <div className="mx-auto flex h-16 max-w-6xl items-center justify-between px-4 sm:px-6">
          <Link href="/" className="flex items-center gap-2.5">
            <ProvioAppIcon className="h-8 w-8" priority />
            <div>
              <div className="text-[15px] font-extrabold leading-none tracking-tight text-slate-900">
                PROViO
              </div>
              <div className="text-[10px] font-semibold uppercase tracking-[0.12em] text-blue-700">
                Business Platform
              </div>
            </div>
          </Link>

          <div className="flex items-center gap-2 sm:gap-3">
            <Link
              href="/affiliate/login"
              className="hidden items-center gap-1.5 rounded-full border border-blue-200 bg-blue-50 px-3 py-1.5 text-xs font-semibold text-[#1342A3] transition hover:bg-blue-100 sm:inline-flex"
            >
              <Handshake className="h-3.5 w-3.5" />
              Affiliate Program
            </Link>
            <Link
              href="/login"
              className="inline-flex items-center gap-1.5 rounded-xl bg-gradient-to-r from-[#0B2A6B] via-[#1342A3] to-[#1D63DC] px-4 py-2 text-xs font-semibold text-white shadow-sm transition hover:brightness-110"
            >
              Masuk
              <ArrowRight className="h-3.5 w-3.5" />
            </Link>
          </div>
        </div>
      </header>

      <main className="relative z-10 mx-auto max-w-6xl px-4 py-12 sm:px-6 sm:py-16">
        {/* Hero */}
        <div className="mx-auto max-w-2xl text-center">
          <div className="inline-flex items-center gap-1.5 rounded-full border border-blue-200 bg-blue-50 px-3 py-1 text-xs font-semibold text-blue-700">
            <Sparkles className="h-3.5 w-3.5" />
            Harga Transparan • Tanpa Biaya Tersembunyi
          </div>
          <h1 className="mt-4 text-3xl font-extrabold tracking-tight text-slate-900 sm:text-5xl">
            Harga Software Omnichannel yang Tumbuh Bersama{" "}
            <span className="bg-gradient-to-r from-[#0B2A6B] via-[#1342A3] to-[#1D63DC] bg-clip-text text-transparent">
              Bisnis Anda
            </span>
          </h1>
          <p className="mt-3 text-sm leading-relaxed text-slate-600 sm:text-base">
            Setiap paket sudah termasuk <strong>kuota pesanan bulanan, mulai 1.500 pesanan</strong>. Butuh lebih banyak?
            Cukup top up kuota pesanan kapan saja sesuai kebutuhan.
          </p>

          {/* Billing cycle toggle */}
          <div className="mt-7 inline-flex items-center rounded-xl border border-slate-200 bg-slate-100 p-1 text-xs font-semibold">
            <button
              type="button"
              onClick={() => setBilling("monthly")}
              className={`rounded-lg px-4 py-2 transition ${
                billing === "monthly"
                  ? "bg-white text-slate-900 shadow-sm"
                  : "text-slate-500 hover:text-slate-800"
              }`}
            >
              Bulanan
            </button>
            <button
              type="button"
              onClick={() => setBilling("yearly")}
              className={`inline-flex items-center gap-1.5 rounded-lg px-4 py-2 transition ${
                billing === "yearly"
                  ? "bg-white text-slate-900 shadow-sm"
                  : "text-slate-500 hover:text-slate-800"
              }`}
            >
              Tahunan
              <span className="rounded-full bg-emerald-100 px-2 py-0.5 text-[10px] font-bold text-emerald-700">
                Hemat 15%
              </span>
            </button>
          </div>
        </div>

        {/* Plans Grid */}
        <div className="mt-10 grid grid-cols-1 gap-5 md:grid-cols-2 lg:grid-cols-4">
          {PLANS.map((plan) => {
            const effectiveMonthly =
              billing === "yearly" && plan.priceMonthly > 0
                ? Math.round(plan.priceMonthly * 0.85)
                : plan.priceMonthly;

            return (
              <div
                key={plan.code}
                className={`relative flex flex-col rounded-2xl border p-6 transition ${
                  plan.enterprise
                    ? "border-blue-800 bg-gradient-to-b from-[#0B2A6B] via-[#0F317A] to-[#1342A3] text-white shadow-xl shadow-blue-950/25"
                    : plan.highlighted
                      ? "border-blue-500 bg-white shadow-xl shadow-blue-600/10 ring-1 ring-blue-500"
                      : "border-slate-200 bg-white shadow-sm hover:border-blue-200 hover:shadow-md"
                }`}
              >
                {plan.badge && (
                  <span
                    className={`absolute -top-3 left-5 inline-flex items-center gap-1 rounded-full px-3 py-0.5 text-[11px] font-bold shadow-sm ${
                      plan.enterprise
                        ? "bg-amber-400 text-slate-950"
                        : "bg-blue-600 text-white"
                    }`}
                  >
                    {plan.enterprise && <Crown className="h-3 w-3" />}
                    {plan.badge}
                  </span>
                )}

                <div>
                  <h2
                    className={`text-lg font-extrabold ${
                      plan.enterprise ? "text-white" : "text-slate-900"
                    }`}
                  >
                    {plan.name}
                  </h2>
                  <p
                    className={`mt-1 text-xs leading-relaxed ${
                      plan.enterprise ? "text-blue-100" : "text-slate-500"
                    }`}
                  >
                    {plan.tagline}
                  </p>
                </div>

                <div className="mt-5">
                  <div className="flex items-baseline gap-1">
                    <span
                      className={`text-3xl font-extrabold tracking-tight tabular-nums ${
                        plan.enterprise ? "text-white" : "text-slate-900"
                      }`}
                    >
                      {formatIDR(effectiveMonthly)}
                    </span>
                    <span
                      className={`text-xs font-medium ${
                        plan.enterprise ? "text-blue-200" : "text-slate-500"
                      }`}
                    >
                      /bulan
                    </span>
                  </div>
                  {billing === "yearly" && plan.priceMonthly > 0 && (
                    <div
                      className={`mt-1 text-[11px] ${
                        plan.enterprise ? "text-sky-200" : "text-emerald-700"
                      }`}
                    >
                      Ditagih {formatIDR(effectiveMonthly * 12)} / tahun (belum PPN 11%)
                    </div>
                  )}
                  {billing === "monthly" && plan.priceMonthly > 0 && (
                    <div
                      className={`mt-1 text-[11px] ${
                        plan.enterprise ? "text-blue-200" : "text-slate-400"
                      }`}
                    >
                      Belum termasuk PPN 11%
                    </div>
                  )}
                  {plan.priceMonthly === 0 && (
                    <div className="mt-1 text-[11px] text-emerald-700">
                      Gratis selamanya untuk 1 toko
                    </div>
                  )}
                </div>

                {/* Quotas */}
                <div
                  className={`mt-5 space-y-2 border-y py-4 text-xs ${
                    plan.enterprise
                      ? "border-white/15 text-blue-50"
                      : "border-slate-100 text-slate-700"
                  }`}
                >
                  <div className="flex items-center gap-2">
                    <Users className="h-3.5 w-3.5 opacity-80" />
                    <span>
                      <strong>{plan.users}</strong> user
                    </span>
                  </div>
                  <div className="flex items-center gap-2">
                    <Store className="h-3.5 w-3.5 opacity-80" />
                    <span>
                      <strong>{plan.stores}</strong> toko
                    </span>
                  </div>
                  <div className="flex items-center gap-2">
                    <ShoppingBag className="h-3.5 w-3.5 opacity-80" />
                    <span>{plan.orders}</span>
                  </div>
                  <div className="flex items-center gap-2">
                    <History className="h-3.5 w-3.5 opacity-80" />
                    <span>{plan.retention}</span>
                  </div>
                </div>

                {/* Feature checklist */}
                <ul className="mt-5 flex-1 space-y-2.5 text-xs">
                  {plan.features.map((f) => (
                    <li key={f} className="flex items-start gap-2">
                      <Check
                        className={`mt-0.5 h-3.5 w-3.5 shrink-0 ${
                          plan.enterprise ? "text-sky-300" : "text-emerald-600"
                        }`}
                      />
                      <span className={plan.enterprise ? "text-blue-50" : "text-slate-600"}>
                        {f}
                      </span>
                    </li>
                  ))}
                </ul>

                <Link
                  href="/login"
                  className={`mt-6 inline-flex w-full items-center justify-center gap-1.5 rounded-xl py-2.5 text-xs font-bold transition ${
                    plan.enterprise
                      ? "bg-white text-[#0B2A6B] shadow-sm hover:bg-blue-50"
                      : plan.highlighted
                        ? "bg-gradient-to-r from-[#0B2A6B] via-[#1342A3] to-[#1D63DC] text-white shadow-md shadow-blue-700/20 hover:brightness-110"
                        : "border border-slate-200 bg-slate-50 text-slate-800 hover:border-blue-200 hover:bg-blue-50 hover:text-blue-700"
                  }`}
                >
                  {plan.priceMonthly === 0 ? "Mulai Gratis" : "Pilih Paket"}
                  <ArrowRight className="h-3.5 w-3.5" />
                </Link>
              </div>
            );
          })}
        </div>

        {/* Top Up Kuota Pesanan Section */}
        <section className="mt-14">
          <div className="mx-auto max-w-2xl text-center">
            <div className="inline-flex items-center gap-1.5 rounded-full border border-emerald-200 bg-emerald-50 px-3 py-1 text-xs font-semibold text-emerald-700">
              <Coins className="h-3.5 w-3.5" />
              Add-On Fleksibel
            </div>
            <h2 className="mt-3 text-2xl font-extrabold tracking-tight text-slate-900 sm:text-3xl">
              Top Up Kuota Pesanan
            </h2>
            <p className="mt-2 text-sm text-slate-600">
              Melewati <strong>kuota pesanan bulanan</strong> paket Anda? Beli tambahan kuota kapan saja —
              saldo ditambahkan ke akun Anda dan tidak hangus tiap akhir bulan.
            </p>
          </div>

          <div className="mt-8 grid grid-cols-1 gap-5 md:grid-cols-3">
            {TOPUP_PACKAGES.map((pkg) => (
              <div
                key={pkg.code}
                className={`relative flex flex-col rounded-2xl border p-6 transition ${
                  pkg.best
                    ? "border-emerald-500 bg-gradient-to-b from-emerald-50/70 via-white to-white shadow-lg shadow-emerald-600/10 ring-1 ring-emerald-500"
                    : "border-slate-200 bg-white shadow-sm hover:border-blue-200 hover:shadow-md"
                }`}
              >
                {pkg.badge && (
                  <span
                    className={`absolute -top-3 left-5 rounded-full px-3 py-0.5 text-[11px] font-bold shadow-sm ${
                      pkg.best ? "bg-emerald-600 text-white" : "bg-blue-100 text-blue-800"
                    }`}
                  >
                    {pkg.badge}
                  </span>
                )}

                <div className="flex items-start justify-between gap-2">
                  <div>
                    <h3 className="text-base font-extrabold text-slate-900">{pkg.name}</h3>
                    <p className="mt-0.5 text-xs text-slate-500">{pkg.desc}</p>
                  </div>
                  <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-blue-50 text-blue-700">
                    <Coins className="h-4 w-4" />
                  </span>
                </div>

                <div className="mt-4 rounded-xl border border-slate-100 bg-slate-50 px-3.5 py-2.5">
                  <div className="text-[11px] font-medium text-slate-500">Tambahan Kuota</div>
                  <div className="text-xl font-extrabold text-slate-900 tabular-nums">
                    +{new Intl.NumberFormat("id-ID").format(pkg.orders)} pesanan
                  </div>
                </div>

                <div className="mt-4 flex items-baseline justify-between">
                  <div>
                    <div className="text-2xl font-extrabold tracking-tight text-slate-900 tabular-nums">
                      {formatIDR(pkg.price)}
                    </div>
                    <div className="text-[11px] text-slate-400">Belum termasuk PPN 11%</div>
                  </div>
                  <span className="rounded-full bg-slate-100 px-2.5 py-1 text-[11px] font-semibold text-slate-700">
                    {pkg.unitLabel}
                  </span>
                </div>

                <Link
                  href="/billing"
                  className={`mt-5 inline-flex w-full items-center justify-center gap-1.5 rounded-xl py-2.5 text-xs font-bold transition ${
                    pkg.best
                      ? "bg-emerald-600 text-white shadow-sm hover:bg-emerald-700"
                      : "border border-slate-200 bg-slate-50 text-slate-800 hover:border-blue-200 hover:bg-blue-50 hover:text-blue-700"
                  }`}
                >
                  Top Up Sekarang
                  <ArrowRight className="h-3.5 w-3.5" />
                </Link>
              </div>
            ))}
          </div>
        </section>

        {/* Footer note */}
        <p className="mt-10 text-center text-xs text-slate-500">
          Semua harga belum termasuk PPN 11%. Ingin penghasilan tambahan?{" "}
          <Link href="/affiliate/login" className="font-semibold text-blue-700 hover:underline">
            Gabung Program Affiliate PROViO (komisi 20% berulang hingga 50x)
          </Link>
          .
        </p>
      </main>
    </div>
  );
}
