"use client";

import { FormEvent, Suspense, useEffect, useRef, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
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
  Sparkles,
  TrendingUp,
  Megaphone,
  User,
  Wallet,
} from "lucide-react";
import { api } from "@/lib/api/client";
import { useLocale } from "@/lib/i18n";
import { aff, affErrorMessage } from "@/features/affiliate/api";
import { ProvioAppIcon } from "@/components/brand/provio";
import { InstallAppItem } from "@/features/pwa/pwa";
import {
  evaluatePasswordStrength,
  PASSWORD_POLICY_ERROR,
} from "@/lib/auth/password-policy";

function safeAffiliateNext(raw: string | null): string {
  return raw &&
    raw.startsWith("/affiliate/") &&
    !raw.startsWith("//") &&
    !raw.startsWith("/affiliate/login")
    ? raw
    : "/affiliate/dashboard";
}

function AffiliateLoginForm() {
  const { t } = useLocale();
  const router = useRouter();
  const params = useSearchParams();
  const next = safeAffiliateNext(params.get("next"));
  const resetToken = (params.get("reset") || "").trim();

  const [mode, setMode] = useState<"login" | "register" | "forgot" | "reset">(
    resetToken ? "reset" : "login",
  );
  const [fullName, setFullName] = useState("");
  const [phone, setPhone] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [showPw, setShowPw] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");
  // Synchronous lock: state updates are async, so a fast double click or
  // double Enter could fire two requests before `submitting` re-renders.
  const inFlight = useRef(false);
  // After a successful login we navigate away; keep the form locked meanwhile.
  const [redirecting, setRedirecting] = useState(false);
  // Forgot-password resend cooldown (matches the 60s server-side cooldown).
  const [cooldownUntil, setCooldownUntil] = useState(0);
  const [now, setNow] = useState(() => Date.now());
  const [googleBusy, setGoogleBusy] = useState(false);
  const cooldownLeft = Math.max(0, Math.ceil((cooldownUntil - now) / 1000));
  const busy = submitting || redirecting;

  const activePw = mode === "reset" ? newPassword : password;
  const strength = evaluatePasswordStrength(activePw);

  useEffect(() => {
    if (resetToken) {
      setMode("reset");
    }
  }, [resetToken]);

  // Already signed in: go straight to the requested affiliate page (same as Backoffice).
  // Plain fetch on purpose: a 401 here just means "not signed in yet" and must
  // never trigger the shared api() client's redirect to the merchant /login.
  useEffect(() => {
    if (resetToken) return;
    let cancelled = false;
    fetch("/api/v1/affiliate/me", {
      credentials: "same-origin",
      cache: "no-store",
      headers: { Accept: "application/json" },
    })
      .then((res) => {
        if (res.ok && !cancelled) router.replace(next);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [router, next, resetToken]);

  useEffect(() => {
    const code = params.get("error");
    if (!code) return;
    const map: Record<string, string> = {
      google_denied: "Login Google dibatalkan.",
      google_disabled: "Login Google belum tersedia saat ini.",
      account_blocked: "Akun affiliate Anda sedang dinonaktifkan.",
      google_failed: "Gagal masuk dengan Google. Silakan coba lagi.",
    };
    setError(map[code] || "Gagal masuk dengan Google. Silakan coba lagi.");
  }, [params]);

  useEffect(() => {
    if (cooldownUntil <= Date.now()) return;
    const t = setInterval(() => {
      setNow(Date.now());
      if (Date.now() >= cooldownUntil) clearInterval(t);
    }, 1000);
    return () => clearInterval(t);
  }, [cooldownUntil]);

  // Coming back via the browser's back button restores the page from bfcache
  // with the Google button still locked; unlock it.
  useEffect(() => {
    const onShow = (e: PageTransitionEvent) => {
      if (e.persisted) setGoogleBusy(false);
    };
    window.addEventListener("pageshow", onShow);
    return () => window.removeEventListener("pageshow", onShow);
  }, []);

  function switchMode(nextMode: "login" | "register" | "forgot") {
    if (inFlight.current) return;
    setMode(nextMode);
    setError("");
    setSuccess("");
  }

  async function submitAuth(e: FormEvent) {
    e.preventDefault();
    if (inFlight.current || redirecting) return;
    setError("");
    setSuccess("");
    if (mode === "register" && !strength.allPassed) {
      setError(PASSWORD_POLICY_ERROR);
      return;
    }
    inFlight.current = true;
    setSubmitting(true);
    let ok = false;
    try {
      if (mode === "login") {
        await aff("/auth/login", {
          method: "POST",
          body: { email: email.trim(), password },
        });
      } else {
        await aff("/auth/register", {
          method: "POST",
          body: {
            email: email.trim(),
            password,
            full_name: fullName.trim(),
            phone: phone.trim(),
          },
        });
      }
      ok = true;
      setRedirecting(true);
      router.replace(next);
    } catch (err) {
      setError(affErrorMessage(err));
    } finally {
      setSubmitting(false);
      // On success stay locked until the next page replaces this one.
      if (!ok) inFlight.current = false;
    }
  }

  async function submitForgot(e: FormEvent) {
    e.preventDefault();
    if (inFlight.current || cooldownLeft > 0) return;
    setError("");
    setSuccess("");
    inFlight.current = true;
    setSubmitting(true);
    try {
      const res = await api<{ message: string }>("/affiliate/auth/forgot-password", {
        method: "POST",
        body: { email: email.trim() },
      });
      setSuccess(
        res.message ||
          "Jika email terdaftar sebagai akun affiliate aktif, tautan reset password telah dikirim.",
      );
      const until = Date.now() + 60_000;
      setNow(Date.now());
      setCooldownUntil(until);
    } catch (err) {
      setError(affErrorMessage(err));
    } finally {
      setSubmitting(false);
      inFlight.current = false;
    }
  }

  async function submitReset(e: FormEvent) {
    e.preventDefault();
    if (inFlight.current) return;
    setError("");
    setSuccess("");
    if (newPassword !== confirmPassword) {
      setError("Password baru dan konfirmasi tidak cocok.");
      return;
    }
    if (!strength.allPassed) {
      setError(PASSWORD_POLICY_ERROR);
      return;
    }
    inFlight.current = true;
    setSubmitting(true);
    try {
      const res = await api<{ message: string }>("/affiliate/auth/reset-password", {
        method: "POST",
        body: { token: resetToken, new_password: newPassword },
      });
      setSuccess(
        res.message || "Password berhasil diperbarui. Silakan masuk kembali.",
      );
      setNewPassword("");
      setConfirmPassword("");
      setMode("login");
      router.replace(
        next !== "/affiliate/dashboard"
          ? `/affiliate/login?next=${encodeURIComponent(next)}`
          : "/affiliate/login",
      );
    } catch (err) {
      setError(affErrorMessage(err));
    } finally {
      setSubmitting(false);
      inFlight.current = false;
    }
  }

  return (
    <div
      data-affiliate-theme="light"
      className="aff-wallpaper relative flex min-h-screen items-center justify-center overflow-hidden p-4 sm:p-6"
    >
      <div className="relative z-10 grid w-full max-w-5xl overflow-hidden rounded-[12px] border border-black/[0.12] bg-white shadow-[0_0_0_0.5px_rgba(0,0,0,0.08),0_22px_70px_-12px_rgba(0,0,0,0.28)] lg:grid-cols-12">
        {/* macOS title bar */}
        <div className="col-span-full flex h-9 items-center border-b border-slate-200 bg-[#f6f6f6]/90 px-3.5">
          <div className="flex items-center gap-2" aria-hidden>
            <span className="h-3 w-3 rounded-full bg-[#ff5f57] shadow-[inset_0_0_0_0.5px_rgba(0,0,0,0.12)]" />
            <span className="h-3 w-3 rounded-full bg-[#febc2e] shadow-[inset_0_0_0_0.5px_rgba(0,0,0,0.12)]" />
            <span className="h-3 w-3 rounded-full bg-[#28c840] shadow-[inset_0_0_0_0.5px_rgba(0,0,0,0.12)]" />
          </div>
          <p className="flex-1 text-center text-[12.5px] font-semibold text-slate-600">
            PROViO Affiliate
          </p>
          <span className="w-[52px]" aria-hidden />
        </div>
        {/* Showcase panel — deep elegant royal blue. Left of the form on desktop,
            below it on mobile so the form stays first. */}
        <div className="relative order-last flex flex-col justify-between overflow-hidden bg-gradient-to-br from-[#0062cc] via-[#007aff] to-[#40a0ff] p-6 text-white sm:p-9 lg:order-none lg:col-span-6">
          <div className="pointer-events-none absolute -right-12 -top-12 h-64 w-64 rounded-full bg-sky-300/20 blur-2xl" />
          <div className="pointer-events-none absolute -bottom-16 -left-10 h-60 w-60 rounded-full bg-blue-400/20 blur-2xl" />

          {/* Brand (the form has its own brand header on mobile) */}
          <div className="relative">
            <div className="hidden items-center gap-3 lg:flex">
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

            <div className="inline-flex items-center gap-1.5 rounded-full border border-white/20 bg-white/10 px-3 py-1 text-xs font-medium text-blue-50 backdrop-blur lg:mt-8">
              <Sparkles className="h-3.5 w-3.5 text-[#ffd60a] drop-shadow-[0_0_6px_rgba(255,214,10,0.8)]" />
              Program Kemitraan Resmi PROViO
            </div>

            <h1 className="mt-4 text-2xl font-bold leading-tight tracking-tight sm:text-3xl">
              Ubah Jaringan Seller Anda Menjadi{" "}
              <span className="text-sky-200">Penghasilan Berulang</span>
            </h1>

            <p className="mt-3 text-sm leading-relaxed text-blue-100/90">
              Rekomendasikan PROViO ke bisnis marketplace &amp; retail. Pantau
              referral, komisi transparan, dan ajukan pencairan kapan saja dari
              satu portal khusus.
            </p>

            {/* Preview commission card */}
            <div className="mt-6 rounded-2xl border border-white/20 bg-white/10 p-4 backdrop-blur-md sm:mt-7">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-2 text-xs font-medium text-blue-50">
                  <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-[8px] bg-gradient-to-br from-[#30d158] to-[#00b894] text-white shadow-[0_4px_12px_-2px_rgba(48,209,88,0.6)] ring-1 ring-white/40">
                    <TrendingUp className="h-3.5 w-3.5" strokeWidth={2.5} />
                  </span>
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
                  <div className="mt-0.5 text-base font-bold whitespace-nowrap text-white sm:text-lg">
                    Rp 50rb
                  </div>
                </div>
                <div>
                  <div className="text-[11px] text-blue-200">Tracking</div>
                  <div className="mt-0.5 text-base font-bold text-sky-200 sm:text-lg">
                    Real-time
                  </div>
                </div>
              </div>
            </div>
          </div>

          {/* Perks footer */}
          <div className="relative mt-6 space-y-2.5 border-t border-white/15 pt-5 text-xs text-blue-50/90 sm:mt-8">
            <div className="flex items-center gap-2.5">
              <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-[9px] bg-gradient-to-br from-[#ffd60a] to-[#ff9f0a] shadow-[0_4px_14px_-2px_rgba(255,159,10,0.65)] text-white ring-1 ring-white/40">
                <BadgePercent className="h-4 w-4" strokeWidth={2.3} />
              </span>
              Kode referral unik otomatis dibuat saat pendaftaran
            </div>
            <div className="flex items-center gap-2.5">
              <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-[9px] bg-gradient-to-br from-[#30d158] to-[#00b894] shadow-[0_4px_14px_-2px_rgba(48,209,88,0.6)] text-white ring-1 ring-white/40">
                <Repeat className="h-4 w-4" strokeWidth={2.3} />
              </span>
              Komisi berulang hingga 50x setiap merchant
            </div>
            <div className="flex items-center gap-2.5">
              <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-[9px] bg-gradient-to-br from-[#ff6ba8] to-[#ff375f] shadow-[0_4px_14px_-2px_rgba(255,55,95,0.6)] text-white ring-1 ring-white/40">
                <Wallet className="h-4 w-4" strokeWidth={2.3} />
              </span>
              Pencairan langsung ke rekening bank pilihan Anda
            </div>
            <div className="flex items-center gap-2.5">
              <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-[9px] bg-gradient-to-br from-[#bf5af2] to-[#7d3cff] shadow-[0_4px_14px_-2px_rgba(191,90,242,0.65)] text-white ring-1 ring-white/40">
                <Megaphone className="h-4 w-4" strokeWidth={2.3} />
              </span>
              {t(
                "Template promosi siap pakai: gambar & caption menarik, tinggal salin dan bagikan",
                "Ready-made promo templates: eye-catching images & captions, just copy and share",
              )}
            </div>
          </div>
        </div>

        {/* Right form panel */}
        <div className="flex flex-col justify-center bg-white p-6 sm:p-10 lg:col-span-6">
          <div className="mb-4">
            <Link
              href="/"
              className="inline-flex items-center gap-1.5 rounded-lg px-2 py-1 -ml-2 text-xs font-semibold text-slate-500 transition hover:bg-slate-100 hover:text-brand-600"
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
              <span className="mt-1 inline-flex w-fit items-center gap-1 rounded-full border border-brand-200/80 bg-brand-50 px-2 py-0.5 text-[10px] font-bold uppercase tracking-[0.12em] text-brand-600">
                <span className="h-1.5 w-1.5 rounded-full bg-brand-500" />
                Affiliate Portal
              </span>
            </div>
          </div>

          <div className="mb-6">
            <div className="text-xs font-semibold uppercase tracking-wider text-brand-600">
              Portal Partner
            </div>
            <h2 className="mt-1 text-2xl font-bold tracking-tight text-slate-900">
              {mode === "login"
                ? "Selamat Datang Kembali"
                : mode === "register"
                  ? "Buat Akun Affiliate"
                  : mode === "forgot"
                    ? "Lupa Kata Sandi"
                    : "Atur Ulang Kata Sandi"}
            </h2>
            <p className="mt-1 text-sm text-slate-500">
              {mode === "login"
                ? "Masuk untuk memantau referral, komisi, dan pencairan dana Anda."
                : mode === "register"
                  ? "Daftar gratis dalam 1 menit dan dapatkan kode referral unik."
                  : mode === "forgot"
                    ? "Masukkan email akun affiliate Anda untuk menerima tautan reset kata sandi."
                    : "Buat kata sandi baru yang kuat untuk mengamankan akun affiliate Anda."}
            </p>
          </div>

          {/* Mode tabs */}
          {(mode === "login" || mode === "register") && (
            <div className="mb-6 grid grid-cols-2 rounded-lg bg-slate-100 p-0.5 text-[13px] font-medium">
              <button
                type="button"
                onClick={() => switchMode("login")}
                className={`rounded-md py-1.5 transition ${
                  mode === "login"
                    ? "bg-white text-slate-900 shadow-sm"
                    : "text-slate-500 hover:text-slate-700"
                }`}
              >
                Masuk
              </button>
              <button
                type="button"
                onClick={() => switchMode("register")}
                className={`rounded-md py-1.5 transition ${
                  mode === "register"
                    ? "bg-white text-slate-900 shadow-sm"
                    : "text-slate-500 hover:text-slate-700"
                }`}
              >
                Daftar Baru
              </button>
            </div>
          )}

          {error && (
            <div className="mb-4 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm font-medium text-rose-700">
              {error}
            </div>
          )}

          {success && (
            <div className="mb-4 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm font-medium text-emerald-800">
              {success}
            </div>
          )}

          <form
            onSubmit={
              mode === "forgot"
                ? submitForgot
                : mode === "reset"
                  ? submitReset
                  : submitAuth
            }
            className="space-y-4"
          >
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
                      className="w-full rounded-xl border border-slate-200 bg-slate-50/50 py-2.5 pl-9 pr-3 text-sm text-slate-900 outline-none transition placeholder:text-slate-400 focus:border-brand-500 focus:bg-white focus:ring-4 focus:ring-brand-100"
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
                      className="w-full rounded-xl border border-slate-200 bg-slate-50/50 py-2.5 pl-9 pr-3 text-sm text-slate-900 outline-none transition placeholder:text-slate-400 focus:border-brand-500 focus:bg-white focus:ring-4 focus:ring-brand-100"
                    />
                  </div>
                </div>
              </div>
            )}

            {mode !== "reset" && (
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
                    className="w-full rounded-xl border border-slate-200 bg-slate-50/50 py-2.5 pl-9 pr-3 text-sm text-slate-900 outline-none transition placeholder:text-slate-400 focus:border-brand-500 focus:bg-white focus:ring-4 focus:ring-brand-100"
                  />
                </div>
              </div>
            )}

            {mode !== "forgot" && (
              <div>
                <div className="mb-1.5 flex items-center justify-between">
                  <label className="block text-xs font-semibold text-slate-700">
                    {mode === "reset" ? "Kata Sandi Baru" : "Kata Sandi"}
                  </label>
                  {mode === "login" && (
                    <button
                      type="button"
                      onClick={() => switchMode("forgot")}
                      className="text-xs font-semibold text-brand-600 transition hover:text-[#284D76] hover:underline"
                    >
                      Lupa kata sandi?
                    </button>
                  )}
                </div>
                <div className="relative">
                  <Lock className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400" />
                  <input
                    type={showPw ? "text" : "password"}
                    required
                    value={mode === "reset" ? newPassword : password}
                    onChange={(e) =>
                      mode === "reset"
                        ? setNewPassword(e.target.value)
                        : setPassword(e.target.value)
                    }
                    placeholder={
                      mode === "reset"
                        ? "Min. 12 karakter (A–z, 0–9, simbol)"
                        : "Masukkan kata sandi"
                    }
                    className="w-full rounded-xl border border-slate-200 bg-slate-50/50 py-2.5 pl-9 pr-10 text-sm text-slate-900 outline-none transition placeholder:text-slate-400 focus:border-brand-500 focus:bg-white focus:ring-4 focus:ring-brand-100"
                  />
                  <button
                    type="button"
                    onClick={() => setShowPw((v) => !v)}
                    className="absolute right-3 top-1/2 -translate-y-1/2 text-slate-400 transition hover:text-blue-600"
                    aria-label={
                      showPw ? "Sembunyikan kata sandi" : "Lihat kata sandi"
                    }
                  >
                    {showPw ? (
                      <EyeOff className="h-4 w-4" />
                    ) : (
                      <Eye className="h-4 w-4" />
                    )}
                  </button>
                </div>

                {mode === "reset" && (
                  <div className="mt-4">
                    <label className="mb-1.5 block text-xs font-semibold text-slate-700">
                      Konfirmasi Kata Sandi Baru
                    </label>
                    <div className="relative">
                      <Lock className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400" />
                      <input
                        type={showPw ? "text" : "password"}
                        required
                        value={confirmPassword}
                        onChange={(e) => setConfirmPassword(e.target.value)}
                        placeholder="Ulangi kata sandi baru"
                        className="w-full rounded-xl border border-slate-200 bg-slate-50/50 py-2.5 pl-9 pr-3 text-sm text-slate-900 outline-none transition placeholder:text-slate-400 focus:border-brand-500 focus:bg-white focus:ring-4 focus:ring-brand-100"
                      />
                    </div>
                  </div>
                )}

                {(mode === "register" || mode === "reset") && (
                  <div className="mt-3 rounded-xl border border-brand-100 bg-brand-50/50 p-3">
                    <div className="mb-2 flex items-center justify-between">
                      <span className="text-[11px] font-medium text-slate-600">
                        Kekuatan Kata Sandi
                      </span>
                      <span
                        className={`text-[11px] font-semibold ${
                          strength.allPassed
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
                        className={`h-full rounded-full transition-all duration-300 ${
                          strength.allPassed
                            ? "bg-emerald-500"
                            : strength.score >= 2
                              ? "bg-amber-500"
                              : "bg-rose-400"
                        }`}
                        style={{
                          width: `${(strength.score / strength.rules.length) * 100}%`,
                        }}
                      />
                    </div>
                    <div className="grid grid-cols-1 gap-1.5 sm:grid-cols-2">
                      {strength.rules.map((r) => (
                        <div
                          key={r.key}
                          className={`flex items-center gap-1.5 text-[11px] ${
                            r.pass
                              ? "font-medium text-emerald-700"
                              : "text-slate-500"
                          }`}
                        >
                          <span
                            className={`flex h-3.5 w-3.5 shrink-0 items-center justify-center rounded-full ${
                              r.pass
                                ? "bg-emerald-500 text-white"
                                : "border border-slate-300 bg-white"
                            }`}
                          >
                            {r.pass && (
                              <Check className="h-2.5 w-2.5 stroke-[3]" />
                            )}
                          </span>
                          {r.label}
                        </div>
                      ))}
                    </div>
                  </div>
                )}
              </div>
            )}

            <button
              type="submit"
              disabled={busy || (mode === "forgot" && cooldownLeft > 0)}
              aria-busy={busy}
              className="group mt-2 flex w-full items-center justify-center gap-2 rounded-lg bg-brand-500 py-2.5 text-[14px] font-semibold text-white shadow-sm transition hover:bg-brand-600 active:scale-[0.99] disabled:opacity-60"
            >
              <span>
                {redirecting
                  ? "Mengalihkan..."
                  : submitting
                  ? "Memproses..."
                  : mode === "forgot" && cooldownLeft > 0
                    ? `Kirim ulang dalam ${cooldownLeft} detik`
                    : mode === "login"
                    ? "Masuk Portal Affiliate"
                    : mode === "register"
                      ? "Daftar & Buat Kode Referral"
                      : mode === "forgot"
                        ? "Kirim Tautan Reset Kata Sandi"
                        : "Simpan Kata Sandi Baru"}
              </span>
              {busy && (
                <span
                  className="h-4 w-4 animate-spin rounded-full border-2 border-white/40 border-t-white"
                  aria-hidden
                />
              )}
              {!busy && !(mode === "forgot" && cooldownLeft > 0) && (
                <ArrowRight className="h-4 w-4 transition-transform group-hover:translate-x-0.5" />
              )}
            </button>

            {(mode === "forgot" || mode === "reset") && (
              <button
                type="button"
                onClick={() => {
                  switchMode("login");
                  if (resetToken) {
                    router.replace(
                      next !== "/affiliate/dashboard"
                        ? `/affiliate/login?next=${encodeURIComponent(next)}`
                        : "/affiliate/login",
                    );
                  }
                }}
                className="flex w-full items-center justify-center gap-1.5 rounded-lg py-2 text-xs font-semibold text-slate-500 transition hover:bg-slate-100 hover:text-brand-600"
              >
                <ArrowLeft className="h-3.5 w-3.5" />
                Kembali ke Login
              </button>
            )}
          </form>

          {/* Partners often sign in from their phone: offer installing the portal. */}
          <div className="mt-3 flex justify-center">
            <InstallAppItem
              label="Pasang aplikasi PROViO Affiliate"
              buttonClassName="inline-flex items-center gap-2 rounded-lg px-3 py-1.5 text-[12.5px] font-medium text-brand-500 transition hover:bg-brand-50"
              hintClassName="mx-auto max-w-xs px-3 pb-1 text-center text-[12px] leading-relaxed text-slate-500"
              manualFallback
            />
          </div>

          <div className="my-5 flex items-center gap-3">
            <div className="h-px flex-1 bg-slate-200" />
            <span className="text-[11px] font-medium uppercase tracking-wider text-slate-400">
              atau
            </span>
            <div className="h-px flex-1 bg-slate-200" />
          </div>

          <a
            href="/api/v1/affiliate/auth/google/start"
            onClick={(e) => {
              if (googleBusy || busy) {
                e.preventDefault();
                return;
              }
              setGoogleBusy(true);
            }}
            aria-disabled={googleBusy || busy}
            className="flex w-full aria-disabled:pointer-events-none aria-disabled:opacity-60 items-center justify-center gap-2.5 rounded-xl border border-slate-200 bg-white py-2.5 text-sm font-semibold text-slate-700 shadow-sm transition hover:border-brand-200 hover:bg-blue-50/50 active:scale-[0.99]"
          >
            <svg
              className="h-4 w-4 shrink-0"
              viewBox="0 0 24 24"
              aria-hidden="true"
            >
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
            <span>
              {googleBusy ? "Mengalihkan ke Google..." : "Lanjutkan dengan Google"}
            </span>
          </a>

          <div className="mt-6 flex items-center justify-between border-t border-slate-100 pt-4 text-xs text-slate-500">
            <span>Bukan partner affiliate?</span>
            <Link
              href="/login"
              className="font-semibold text-brand-600 transition hover:text-[#284D76] hover:underline"
            >
              Login Merchant PROViO
            </Link>
          </div>
        </div>
      </div>
    </div>
  );
}

export default function AffiliateLoginPage() {
  return (
    <Suspense>
      <AffiliateLoginForm />
    </Suspense>
  );
}
