app"use client";

import { FormEvent, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import {
  ArrowLeft,
  ArrowRight,
  BadgePercent,
  Check,
  Eye,
  EyeOff,
  Lock,
  Mail,
  Phone,
  Repeat,
  ShieldCheck,
  Sparkles,
  TrendingUp,
  User,
  Wallet,
} from "lucide-react";
import { aff, affErrorMessage } from "@/features/affiliate/api";
import { ProvioAppIcon } from "@/components/brand/provio";
import {
  evaluatePasswordStrength,
  PASSWORD_POLICY_ERROR,
} from "@/lib/auth/password-policy";

export default function AffiliateLoginPage() {
  const router = useRouter();
  const [mode, setMode] = useState<"login" | "register">("login");
  const [fullName, setFullName] = useState("");
  const [phone, setPhone] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [showPw, setShowPw] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState("");

  const strength = evaluatePasswordStrength(password);

  useEffect(() => {
    if (typeof window === "undefined") return;
    const code = new URLSearchParams(window.location.search).get("error");
    if (!code) return;
    const map: Record<string, string> = {
      google_denied: "Login Google dibatalkan.",
      google_disabled: "Login Google belum tersedia saat ini.",
      account_blocked: "Akun affiliate Anda sedang dinonaktifkan.",
      google_failed: "Gagal masuk dengan Google. Silakan coba lagi.",
    };
    setError(map[code] || "Gagal masuk dengan Google. Silakan coba lagi.");
  }, []);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (mode === "register" && !strength.allPassed) {
      setError(PASSWORD_POLICY_ERROR);
      return;
    }
    setSubmitting(true);
    try {
      if (mode === "login") {
        await aff("/auth/login", { method: "POST", body: { email, password } });
      } else {
        await aff("/auth/register", {
          method: "POST",
          body: { email, password, full_name: fullName, phone },
        });
      }
      router.replace("/affiliate/dashboard");
    } catch (err) {
      setError(affErrorMessage(err));
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="relative flex min-h-screen items-center justify-center overflow-hidden bg-white p-4 sm:p-6">
      {/* Subtle elegant blue atmospheric accents on white */}
      <div className="pointer-events-none absolute -left-40 -top-40 h-[28rem] w-[28rem] rounded-full bg-sky-100/60 blur-3xl" />
      <div className="pointer-events-none absolute -bottom-40 -right-40 h-[28rem] w-[28rem] rounded-full bg-blue-50/90 blur-3xl" />
      <div
        className="pointer-events-none absolute inset-0 opacity-[0.3]"
        style={{
          backgroundImage:
            "radial-gradient(circle at 1px 1px, rgba(96, 145, 196, 0.14) 1px, transparent 0)",
          backgroundSize: "28px 28px",
        }}
      />

      <div className="relative z-10 grid w-full max-w-5xl overflow-hidden rounded-3xl border border-sky-100 bg-white shadow-[0_24px_70px_-24px_rgba(71,115,163,0.2)] lg:grid-cols-12">
        {/* Left showcase panel — deep elegant royal blue */}
        <div className="relative hidden flex-col justify-between overflow-hidden bg-gradient-to-br from-[#0B2A6B] via-[#1342A3] to-[#1D63DC] p-9 text-white lg:col-span-6 lg:flex">
          <div className="pointer-events-none absolute -right-12 -top-12 h-64 w-64 rounded-full bg-sky-300/20 blur-2xl" />
          <div className="pointer-events-none absolute -bottom-16 -left-10 h-60 w-60 rounded-full bg-blue-400/20 blur-2xl" />

          {/* Brand */}
          <div className="relative">
            <div className="flex items-center gap-3">
              <ProvioAppIcon className="h-10 w-10" priority />
              <div className="flex flex-col">
                <div className="text-base font-extrabold leading-none tracking-tight text-white">
                  PROViO
                </div>
                <span className="mt-1.5 inline-flex w-fit items-center gap-1.5 rounded-full border border-sky-200/40 bg-white/15 px-2.5 py-0.5 text-[10px] font-bold uppercase tracking-[0.14em] text-sky-50 backdrop-blur">
                  <span className="h-1.5 w-1.5 rounded-full bg-sky-300 shadow-[0_0_8px_rgba(125,211,252,0.95)]" />
                  Affiliate Partner
                </span>
              </div>
            </div>

            <div className="mt-8 inline-flex items-center gap-1.5 rounded-full border border-white/20 bg-white/10 px-3 py-1 text-xs font-medium text-blue-50 backdrop-blur">
              <Sparkles className="h-3.5 w-3.5 text-sky-200" />
              Program Kemitraan Resmi PROViO
            </div>

            <h1 className="mt-4 text-3xl font-bold leading-tight tracking-tight">
              Ubah Jaringan Seller Anda Menjadi{" "}
              <span className="text-sky-200">Penghasilan Berulang</span>
            </h1>

            <p className="mt-3 text-sm leading-relaxed text-blue-100/90">
              Rekomendasikan PROViO ke bisnis marketplace &amp; retail. Pantau referral,
              komisi transparan, dan ajukan pencairan kapan saja dari satu portal khusus.
            </p>

            {/* Preview commission card */}
            <div className="mt-7 rounded-2xl border border-white/20 bg-white/10 p-4 backdrop-blur-md">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-2 text-xs font-medium text-blue-50">
                  <TrendingUp className="h-4 w-4 text-sky-200" />
                  Simulasi Potensi Komisi Partner
                </div>
                <span className="rounded-full bg-white/20 px-2.5 py-0.5 text-[11px] font-semibold text-white">
                  Aktif
                </span>
              </div>
              <div className="mt-3 grid grid-cols-3 gap-3 border-t border-white/15 pt-3">
                <div>
                  <div className="text-[11px] text-blue-200">Komisi</div>
                  <div className="mt-0.5 text-lg font-bold text-white">20%</div>
                </div>
                <div>
                  <div className="text-[11px] text-blue-200">Min. Tarik</div>
                  <div className="mt-0.5 text-lg font-bold text-white">Rp 50rb</div>
                </div>
                <div>
                  <div className="text-[11px] text-blue-200">Tracking</div>
                  <div className="mt-0.5 text-lg font-bold text-sky-200">Real-time</div>
                </div>
              </div>
            </div>
          </div>

          {/* Perks footer */}
          <div className="relative mt-8 space-y-2.5 border-t border-white/15 pt-5 text-xs text-blue-50/90">
            <div className="flex items-center gap-2.5">
              <span className="flex h-6 w-6 items-center justify-center rounded-lg bg-white/15 text-sky-100">
                <BadgePercent className="h-3.5 w-3.5" />
              </span>
              Kode referral unik otomatis dibuat saat pendaftaran
            </div>
            <div className="flex items-center gap-2.5">
              <span className="flex h-6 w-6 items-center justify-center rounded-lg bg-white/15 text-sky-100">
                <Repeat className="h-3.5 w-3.5" />
              </span>
              Komisi berulang hingga 50x setiap merchant
            </div>
            <div className="flex items-center gap-2.5">
              <span className="flex h-6 w-6 items-center justify-center rounded-lg bg-white/15 text-sky-100">
                <Wallet className="h-3.5 w-3.5" />
              </span>
              Pencairan langsung ke rekening bank pilihan Anda
            </div>
            <div className="flex items-center gap-2.5">
              <span className="flex h-6 w-6 items-center justify-center rounded-lg bg-white/15 text-sky-100">
                <ShieldCheck className="h-3.5 w-3.5" />
              </span>
              Akun &amp; sesi terpisah penuh dari dashboard merchant
            </div>
          </div>
        </div>

        {/* Right form panel */}
        <div className="flex flex-col justify-center bg-white p-6 sm:p-10 lg:col-span-6">
          <div className="mb-4">
            <Link
              href="/"
              className="inline-flex items-center gap-1.5 rounded-lg px-2 py-1 -ml-2 text-xs font-semibold text-slate-500 transition hover:bg-slate-100 hover:text-[#1342A3]"
            >
              <ArrowLeft className="h-3.5 w-3.5" />
              Kembali ke halaman depan
            </Link>
          </div>

          {/* Mobile brand header */}
          <div className="mb-6 flex items-center gap-2.5 lg:hidden">
            <ProvioAppIcon className="h-9 w-9" priority />
            <div className="flex flex-col">
              <div className="text-[15px] font-extrabold leading-none tracking-tight text-slate-900">
                PROViO
              </div>
              <span className="mt-1 inline-flex w-fit items-center gap-1 rounded-full border border-sky-200/80 bg-sky-50 px-2 py-0.5 text-[10px] font-bold uppercase tracking-[0.12em] text-[#3B6EA5]">
                <span className="h-1.5 w-1.5 rounded-full bg-[#5287BF]" />
                Affiliate Portal
              </span>
            </div>
          </div>

          <div className="mb-6">
            <div className="text-xs font-semibold uppercase tracking-wider text-[#3B6EA5]">
              Portal Partner
            </div>
            <h2 className="mt-1 text-2xl font-bold tracking-tight text-slate-900">
              {mode === "login" ? "Selamat Datang Kembali" : "Buat Akun Affiliate"}
            </h2>
            <p className="mt-1 text-sm text-slate-500">
              {mode === "login"
                ? "Masuk untuk memantau referral, komisi, dan pencairan dana Anda."
                : "Daftar gratis dalam 1 menit dan dapatkan kode referral unik."}
            </p>
          </div>

          {/* Mode tabs */}
          <div className="mb-6 grid grid-cols-2 rounded-xl border border-sky-100 bg-sky-50/60 p-1 text-sm font-semibold">
            <button
              type="button"
              onClick={() => {
                setMode("login");
                setError("");
              }}
              className={`rounded-lg py-2.5 transition ${mode === "login"
                ? "bg-white text-[#356396] shadow-sm ring-1 ring-sky-100"
                : "text-slate-500 hover:text-[#356396]"
                }`}
            >
              Masuk
            </button>
            <button
              type="button"
              onClick={() => {
                setMode("register");
                setError("");
              }}
              className={`rounded-lg py-2.5 transition ${mode === "register"
                ? "bg-white text-[#356396] shadow-sm ring-1 ring-sky-100"
                : "text-slate-500 hover:text-[#356396]"
                }`}
            >
              Daftar Baru
            </button>
          </div>

          {error && (
            <div className="mb-4 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm font-medium text-rose-700">
              {error}
            </div>
          )}

          <form onSubmit={onSubmit} className="space-y-4">
            {mode === "register" && (
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    Nama Lengkap
                  </label>
                  <div className="relative">
                    <User className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400" />
                    <input
                      required
                      value={fullName}
                      onChange={(e) => setFullName(e.target.value)}
                      placeholder="Budi Santoso"
                      className="w-full rounded-xl border border-slate-200 bg-slate-50/50 py-2.5 pl-9 pr-3 text-sm text-slate-900 outline-none transition placeholder:text-slate-400 focus:border-blue-600 focus:bg-white focus:ring-4 focus:ring-blue-100"
                    />
                  </div>
                </div>
                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                    No. WhatsApp / HP
                  </label>
                  <div className="relative">
                    <Phone className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400" />
                    <input
                      value={phone}
                      onChange={(e) => setPhone(e.target.value)}
                      placeholder="0812xxxxxxxx"
                      className="w-full rounded-xl border border-slate-200 bg-slate-50/50 py-2.5 pl-9 pr-3 text-sm text-slate-900 outline-none transition placeholder:text-slate-400 focus:border-blue-600 focus:bg-white focus:ring-4 focus:ring-blue-100"
                    />
                  </div>
                </div>
              </div>
            )}

            <div>
              <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                Alamat Email
              </label>
              <div className="relative">
                <Mail className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400" />
                <input
                  type="email"
                  required
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  placeholder="partner@email.com"
                  className="w-full rounded-xl border border-slate-200 bg-slate-50/50 py-2.5 pl-9 pr-3 text-sm text-slate-900 outline-none transition placeholder:text-slate-400 focus:border-blue-600 focus:bg-white focus:ring-4 focus:ring-blue-100"
                />
              </div>
            </div>

            <div>
              <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                Kata Sandi
              </label>
              <div className="relative">
                <Lock className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400" />
                <input
                  type={showPw ? "text" : "password"}
                  required
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="Masukkan kata sandi"
                  className="w-full rounded-xl border border-slate-200 bg-slate-50/50 py-2.5 pl-9 pr-10 text-sm text-slate-900 outline-none transition placeholder:text-slate-400 focus:border-blue-600 focus:bg-white focus:ring-4 focus:ring-blue-100"
                />
                <button
                  type="button"
                  onClick={() => setShowPw((v) => !v)}
                  className="absolute right-3 top-1/2 -translate-y-1/2 text-slate-400 transition hover:text-blue-600"
                  aria-label={showPw ? "Sembunyikan kata sandi" : "Lihat kata sandi"}
                >
                  {showPw ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                </button>
              </div>

              {mode === "register" && (
                <div className="mt-3 rounded-xl border border-blue-100 bg-blue-50/50 p-3">
                  <div className="mb-2 flex items-center justify-between">
                    <span className="text-[11px] font-medium text-slate-600">
                      Kekuatan Kata Sandi
                    </span>
                    <span
                      className={`text-[11px] font-semibold ${strength.allPassed
                        ? "text-emerald-600"
                        : strength.score >= 2
                          ? "text-amber-600"
                          : "text-slate-400"
                        }`}
                    >
                      {strength.score}/{strength.rules.length} terpenuhi
                    </span>
                  </div>
                  <div className="mb-2.5 h-1.5 w-full overflow-hidden rounded-full bg-slate-200">
                    <div
                      className={`h-full rounded-full transition-all duration-300 ${strength.allPassed
                        ? "bg-emerald-500"
                        : strength.score >= 2
                          ? "bg-amber-500"
                          : "bg-rose-400"
                        }`}
                      style={{ width: `${(strength.score / strength.rules.length) * 100}%` }}
                    />
                  </div>
                  <div className="grid grid-cols-1 gap-1.5 sm:grid-cols-2">
                    {strength.rules.map((r) => (
                      <div
                        key={r.key}
                        className={`flex items-center gap-1.5 text-[11px] ${r.pass ? "font-medium text-emerald-700" : "text-slate-500"
                          }`}
                      >
                        <span
                          className={`flex h-3.5 w-3.5 shrink-0 items-center justify-center rounded-full ${r.pass
                            ? "bg-emerald-500 text-white"
                            : "border border-slate-300 bg-white"
                            }`}
                        >
                          {r.pass && <Check className="h-2.5 w-2.5 stroke-[3]" />}
                        </span>
                        {r.label}
                      </div>
                    ))}
                  </div>
                </div>
              )}
            </div>

            <button
              type="submit"
              disabled={submitting}
              className="group mt-2 flex w-full items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-[#0B2A6B] via-[#1342A3] to-[#1D63DC] py-3 text-sm font-semibold text-white shadow-lg shadow-blue-900/20 transition hover:brightness-110 active:scale-[0.99] disabled:opacity-60"
            >
              <span>
                {submitting
                  ? "Memproses..."
                  : mode === "login"
                    ? "Masuk Portal Affiliate"
                    : "Daftar & Buat Kode Referral"}
              </span>
              {!submitting && (
                <ArrowRight className="h-4 w-4 transition-transform group-hover:translate-x-0.5" />
              )}
            </button>
          </form>

          <div className="my-5 flex items-center gap-3">
            <div className="h-px flex-1 bg-slate-200" />
            <span className="text-[11px] font-medium uppercase tracking-wider text-slate-400">
              atau
            </span>
            <div className="h-px flex-1 bg-slate-200" />
          </div>

          <a
            href="/api/v1/affiliate/auth/google/start"
            className="flex w-full items-center justify-center gap-2.5 rounded-xl border border-slate-200 bg-white py-2.5 text-sm font-semibold text-slate-700 shadow-sm transition hover:border-blue-200 hover:bg-blue-50/50 active:scale-[0.99]"
          >
            <svg className="h-4 w-4 shrink-0" viewBox="0 0 24 24" aria-hidden="true">
              <path
                fill="#4285F4"
                d="M23.52 12.27c0-.85-.08-1.68-.22-2.48H12v4.69h6.46a5.52 5.52 0 0 1-2.4 3.62v3h3.88c2.27-2.09 3.58-5.17 3.58-8.83z"
              />
              <path
                fill="#34A853"
                d="M12 24c3.24 0 5.95-1.07 7.94-2.9l-3.88-3c-1.07.72-2.44 1.15-4.06 1.15-3.13 0-5.78-2.11-6.73-4.96H1.26v3.11A12 12 0 0 0 12 24z"
              />
              <path
                fill="#FBBC05"
                d="M5.27 14.29A7.18 7.18 0 0 1 4.9 12c0-.8.14-1.57.37-2.29V6.6H1.26A12 12 0 0 0 0 12c0 1.94.46 3.77 1.26 5.4l4.01-3.11z"
              />
              <path
                fill="#EA4335"
                d="M12 4.75c1.76 0 3.34.61 4.58 1.8l3.44-3.44C17.95 1.19 15.24 0 12 0A12 12 0 0 0 1.26 6.6l4.01 3.11C6.22 6.86 8.87 4.75 12 4.75z"
              />
            </svg>
            <span>Lanjutkan dengan Google</span>
          </a>

          <div className="mt-6 flex items-center justify-between border-t border-slate-100 pt-4 text-xs text-slate-500">
            <span>Bukan partner affiliate?</span>
            <Link
              href="/login"
              className="font-semibold text-[#356396] transition hover:text-[#284D76] hover:underline"
            >
              Login Merchant PROViO
            </Link>
          </div>
        </div>
      </div>
    </div>
  );
}
