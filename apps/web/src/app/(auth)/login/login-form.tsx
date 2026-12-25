"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { ArrowLeft, ArrowRight, Eye, EyeOff, KeyRound, LoaderCircle, Lock, Mail, RefreshCw, ShieldCheck, Timer } from "lucide-react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { useForm } from "react-hook-form";
import { useQueryClient } from "@tanstack/react-query";
import { clearTenantBrowserCache } from "@/app/providers";
import { Alert } from "@/components/ui/alert";
import { ApiError } from "@/lib/api/client";
import { sendEncryptedAuthRequest } from "@/lib/auth/payload-crypto";
import { useLocale } from "@/lib/i18n/locale-context";
import { cn } from "@/lib/utils/format";
import { ProvioBrandHeader } from "../_components/auth-scene";
import { VisualCaptchaBox, type CaptchaChallengeData } from "../_components/visual-captcha-box";
import { loginSchema, type LoginInput } from "@/lib/validation/schemas";

const REMEMBER_EMAIL_KEY = "sentrix_remember_email";

type LoginResponse = {
  otp_required?: boolean;
  challenge_id?: string;
  masked_email?: string;
  device_label?: string;
  expires_in_seconds?: number;
  resend_after_seconds?: number;
  expires_at?: string;
};

type OtpChallengeState = {
  challengeId: string;
  maskedEmail: string;
  deviceLabel: string;
  identifierUsed: string;
};

const DEFAULT_POST_LOGIN_PATH = "/dashboard";

const LOGIN_ERRORS: Record<string, { id: string; en: string }> = {
  google_state: {
    id: "Sesi login Google kedaluwarsa atau tidak valid. Coba lagi.",
    en: "Google sign-in session expired or invalid. Please try again.",
  },
  google_denied: {
    id: "Login dengan Google dibatalkan.",
    en: "Google sign-in was cancelled.",
  },
  google_not_invited: {
    id: "Akses ditolak. Saat ini hanya akun utama dan email yang telah menerima undangan resmi yang dapat masuk ke PROViO.",
    en: "Access denied. Currently only primary accounts and officially invited emails can sign in to PROViO.",
  },
  google_no_account: {
    id: "Email ini sudah tertaut ke identitas akun Google yang berbeda.",
    en: "This email is already linked to a different Google account identity.",
  },
  google_no_membership: {
    id: "Akun Anda belum memiliki akses ke Seller atau Store mana pun.",
    en: "Your account does not have access to any Seller or Store yet.",
  },
  google_email_unverified: {
    id: "Email akun Google Anda belum terverifikasi.",
    en: "Your Google account email is not verified yet.",
  },
  google_domain: {
    id: "Domain akun Google ini tidak diizinkan untuk PROViO.",
    en: "This Google account domain is not allowed for PROViO.",
  },
  google_merchant: {
    id: "Permintaan login tidak valid. Coba lagi.",
    en: "Invalid login request. Please try again.",
  },
  google_failed: {
    id: "Login dengan Google gagal. Coba lagi.",
    en: "Google sign-in failed. Please try again.",
  },
};

function formatCooldownTimer(totalSec: number, isEN: boolean): string {
  const s = Math.max(0, Math.ceil(totalSec));
  const m = Math.floor(s / 60);
  const rem = s % 60;
  if (m > 0) {
    return `${String(m).padStart(2, "0")}:${String(rem).padStart(2, "0")}`;
  }
  return isEN ? `${rem} sec` : `${rem} detik`;
}

function GoogleMark() {
  return (
    <svg viewBox="0 0 48 48" className="h-4 w-4 shrink-0" aria-hidden="true">
      <path
        fill="#FFC107"
        d="M43.6 20.5H42V20H24v8h11.3C33.7 32.7 29.2 36 24 36c-6.6 0-12-5.4-12-12s5.4-12 12-12c3.1 0 5.9 1.2 8 3.1l5.7-5.7C34 6.1 29.3 4 24 4 12.9 4 4 12.9 4 24s8.9 20 20 20 20-8.9 20-20c0-1.3-.1-2.4-.4-3.5z"
      />
      <path
        fill="#FF3D00"
        d="M6.3 14.7l6.6 4.8C14.7 15.1 19 12 24 12c3.1 0 5.9 1.2 8 3.1l5.7-5.7C34 6.1 29.3 4 24 4 16.3 4 9.7 8.3 6.3 14.7z"
      />
      <path
        fill="#4CAF50"
        d="M24 44c5.2 0 9.9-2 13.4-5.2l-6.2-5.2c-2 1.5-4.5 2.4-7.2 2.4-5.2 0-9.6-3.3-11.3-8l-6.5 5C9.5 39.6 16.2 44 24 44z"
      />
      <path
        fill="#1976D2"
        d="M43.6 20.5H42V20H24v8h11.3c-.8 2.2-2.2 4.2-4.1 5.6l6.2 5.2C37 39.2 44 34 44 24c0-1.3-.1-2.4-.4-3.5z"
      />
    </svg>
  );
}

function MicrosoftMark() {
  return (
    <svg viewBox="0 0 21 21" className="h-[15px] w-[15px] shrink-0" aria-hidden="true">
      <rect x="1" y="1" width="9" height="9" fill="#F25022" />
      <rect x="11" y="1" width="9" height="9" fill="#7FBA00" />
      <rect x="1" y="11" width="9" height="9" fill="#00A4EF" />
      <rect x="11" y="11" width="9" height="9" fill="#FFB900" />
    </svg>
  );
}

export function LoginForm({ googleEnabled }: { googleEnabled: boolean }) {
  const { locale, t } = useLocale();
  const isEN = locale === "en";
  const router = useRouter();
  const queryClient = useQueryClient();
  const params = useSearchParams();
  const next = DEFAULT_POST_LOGIN_PATH;
  const oauthErrorEntry = LOGIN_ERRORS[params.get("error") ?? ""];
  const oauthError = oauthErrorEntry ? (isEN ? oauthErrorEntry.en : oauthErrorEntry.id) : undefined;
  const resetSuccess = params.get("reset") === "success";

  const [showPassword, setShowPassword] = useState(false);
  const [rememberMe, setRememberMe] = useState(true);
  const [redirectingGoogle, setRedirectingGoogle] = useState(false);
  const [serverError, setServerError] = useState<string | null>(null);
  const [providerNotice, setProviderNotice] = useState<string | null>(null);

  // Progressive wrong-password cooldown & 3x3 visual CAPTCHA state (modeled on Loopa Seller)
  const [loginCooldown, setLoginCooldown] = useState(0);
  const [captchaRequired, setCaptchaRequired] = useState(false);
  const [captchaChallenge, setCaptchaChallenge] = useState<CaptchaChallengeData | null>(null);
  const [captchaPicked, setCaptchaPicked] = useState<number[]>([]);
  const [captchaNonce, setCaptchaNonce] = useState(0);
  const [captchaError, setCaptchaError] = useState<string | null>(null);
  const [captchaShake, setCaptchaShake] = useState(false);

  // New-Device Email OTP step-up state
  const [otpChallenge, setOtpChallenge] = useState<OtpChallengeState | null>(null);
  const [otpCode, setOtpCode] = useState("");
  const [trustThisDevice, setTrustThisDevice] = useState(true);
  const [verifyingOtp, setVerifyingOtp] = useState(false);
  const [resendingOtp, setResendingOtp] = useState(false);
  const [resendCooldown, setResendCooldown] = useState(0);

  const {
    register,
    handleSubmit,
    setValue,
    formState: { errors, isSubmitting },
  } = useForm<LoginInput>({
    resolver: zodResolver(loginSchema),
    defaultValues: { email: "", password: "" },
  });

  useEffect(() => {
    try {
      const saved = window.localStorage.getItem(REMEMBER_EMAIL_KEY);
      if (saved) {
        setValue("email", saved);
      }
    } catch {
      // Ignore storage access errors in restricted privacy modes
    }
  }, [setValue]);

  useEffect(() => {
    if (resendCooldown <= 0) return;
    const t = window.setInterval(() => {
      setResendCooldown((prev) => (prev > 0 ? prev - 1 : 0));
    }, 1000);
    return () => window.clearInterval(t);
  }, [resendCooldown]);

  useEffect(() => {
    if (loginCooldown <= 0) return;
    const t = window.setInterval(() => {
      setLoginCooldown((prev) => (prev > 0 ? prev - 1 : 0));
    }, 1000);
    return () => window.clearInterval(t);
  }, [loginCooldown]);

  function refreshCaptcha(msg: string | null = null) {
    setCaptchaChallenge(null);
    setCaptchaPicked([]);
    setCaptchaError(msg);
    setCaptchaNonce((n) => n + 1);
  }

  function triggerCaptchaShake() {
    setCaptchaShake(true);
    window.setTimeout(() => setCaptchaShake(false), 480);
  }

  function finishAuthenticatedNavigation(identifier: string) {
    clearTenantBrowserCache();
    queryClient.clear();
    try {
      if (rememberMe) {
        window.localStorage.setItem(REMEMBER_EMAIL_KEY, identifier);
      } else {
        window.localStorage.removeItem(REMEMBER_EMAIL_KEY);
      }
    } catch {
      // Ignore storage errors
    }
    router.replace(next);
    router.refresh();
  }

  async function onSubmit(values: LoginInput) {
    if (loginCooldown > 0) return;
    setServerError(null);
    setProviderNotice(null);
    setCaptchaError(null);

    if (captchaRequired && (!captchaChallenge?.token || captchaPicked.length === 0)) {
      triggerCaptchaShake();
      setCaptchaError(t("Pilih semua gambar yang sesuai terlebih dahulu.", "Please select all matching images first."));
      return;
    }

    try {
      const payload: Record<string, unknown> = {
        email: values.email.trim(),
        password: values.password,
      };
      if (captchaRequired && captchaChallenge?.token) {
        payload.captcha_token = captchaChallenge.token;
        payload.captcha_answer = [...captchaPicked].sort((a, b) => a - b);
      }

      const res = await sendEncryptedAuthRequest<LoginResponse>("/auth/login", payload);

      setCaptchaRequired(false);
      setCaptchaChallenge(null);
      setCaptchaPicked([]);
      setLoginCooldown(0);

      if (res?.otp_required && res.challenge_id) {
        setOtpChallenge({
          challengeId: res.challenge_id,
          maskedEmail: res.masked_email || t("email terdaftar Anda", "your registered email"),
          deviceLabel: res.device_label || t("Perangkat baru", "New device"),
          identifierUsed: values.email.trim(),
        });
        setOtpCode("");
        setTrustThisDevice(rememberMe);
        setResendCooldown(res.resend_after_seconds ?? 45);
        return;
      }

      finishAuthenticatedNavigation(values.email.trim());
    } catch (err) {
      if (err instanceof ApiError) {
        const det = err.details ?? {};
        const needCaptcha = Boolean(det.captcha_required);
        const retrySec = typeof det.retry_after_seconds === "number" ? det.retry_after_seconds : 0;

        if (det.field === "captcha" || err.code.startsWith("captcha_")) {
          triggerCaptchaShake();
          if (captchaRequired) {
            refreshCaptcha(err.message);
          } else {
            setCaptchaRequired(true);
            setCaptchaError(err.message);
          }
          return;
        }

        if (needCaptcha) {
          if (captchaRequired) {
            refreshCaptcha(null);
          } else {
            setCaptchaRequired(true);
          }
        }
        if (retrySec > 0) {
          setLoginCooldown(retrySec);
        }

        if (err.code === "account_not_allowed") {
          setServerError(err.message);
        } else if (err.code === "login_cooldown") {
          setServerError(err.message);
        } else if (err.status === 401) {
          setServerError(t("Email/username atau kata sandi salah.", "Incorrect email/username or password."));
        } else if (err.status === 403) {
          setServerError(err.message || t("Akun ini belum memiliki akses ke Seller atau Store mana pun.", "This account does not have access to any Seller or Store yet."));
        } else if (err.status === 429) {
          setServerError(err.message || t("Terlalu banyak percobaan login. Silakan tunggu sebentar lalu coba lagi.", "Too many login attempts. Please wait a moment and try again."));
        } else if (err.code === "otp_delivery_failed" || err.code.startsWith("auth_payload_") || err.status === 0) {
          setServerError(err.message);
        } else {
          setServerError(err.message || t("Login gagal. Coba lagi beberapa saat lagi.", "Sign in failed. Please try again in a moment."));
        }
      } else if (err instanceof Error && err.message.includes("Web Crypto")) {
        setServerError(err.message);
      } else {
        setServerError(t("Login gagal. Coba lagi beberapa saat lagi.", "Sign in failed. Please try again in a moment."));
      }
    }
  }

  async function handleVerifyOtp(e: React.FormEvent) {
    e.preventDefault();
    if (!otpChallenge || verifyingOtp) return;
    const cleanCode = otpCode.replace(/\D/g, "").slice(0, 6);
    if (cleanCode.length !== 6) {
      setServerError(t("Masukkan 6 digit kode OTP yang dikirim ke email Anda.", "Enter the 6-digit OTP code sent to your email."));
      return;
    }
    setVerifyingOtp(true);
    setServerError(null);
    setProviderNotice(null);
    try {
      await sendEncryptedAuthRequest("/auth/login/verify-otp", {
        challenge_id: otpChallenge.challengeId,
        otp_code: cleanCode,
        trust_device: trustThisDevice,
      });
      finishAuthenticatedNavigation(otpChallenge.identifierUsed);
    } catch (err) {
      if (err instanceof ApiError && err.code === "invalid_otp") {
        setServerError(err.message);
      } else if (err instanceof ApiError && err.code === "otp_expired") {
        setOtpChallenge(null);
        setOtpCode("");
        setServerError(err.message);
      } else if (err instanceof ApiError) {
        setServerError(err.message);
      } else {
        setServerError(t("Verifikasi OTP gagal. Silakan coba lagi.", "OTP verification failed. Please try again."));
      }
    } finally {
      setVerifyingOtp(false);
    }
  }

  async function handleResendOtp() {
    if (!otpChallenge || resendingOtp || resendCooldown > 0) return;
    setResendingOtp(true);
    setServerError(null);
    setProviderNotice(null);
    try {
      const res = await sendEncryptedAuthRequest<LoginResponse>("/auth/login/resend-otp", {
        challenge_id: otpChallenge.challengeId,
      });
      setOtpCode("");
      setResendCooldown(res?.resend_after_seconds ?? 45);
      setProviderNotice(
        isEN
          ? `A new OTP code has been sent to ${res?.masked_email || otpChallenge.maskedEmail}.`
          : `Kode OTP baru telah dikirim ke ${res?.masked_email || otpChallenge.maskedEmail}.`,
      );
    } catch (err) {
      if (err instanceof ApiError && err.code === "otp_expired") {
        setOtpChallenge(null);
        setServerError(err.message);
      } else if (err instanceof ApiError) {
        setServerError(err.message);
      } else {
        setServerError(t("Gagal mengirim ulang kode OTP.", "Failed to resend OTP code."));
      }
    } finally {
      setResendingOtp(false);
    }
  }

  function signInWithGoogle() {
    setServerError(null);
    if (!googleEnabled) {
      setProviderNotice(
        t(
          "Login dengan Google belum dikonfigurasi di server ini. Silakan masuk menggunakan email dan kata sandi.",
          "Google sign-in is not configured on this server. Please sign in using your email and password.",
        ),
      );
      return;
    }
    setProviderNotice(null);
    setRedirectingGoogle(true);
    const qs = new URLSearchParams({ next });
    window.location.assign(`/api/v1/auth/google/start?${qs.toString()}`);
  }

  function signInWithMicrosoft() {
    setServerError(null);
    setProviderNotice(
      t(
        "Integrasi Single Sign-On Microsoft belum diaktifkan untuk organisasi ini. Silakan masuk dengan email atau Google.",
        "Microsoft Single Sign-On is not enabled for this organization yet. Please sign in with email or Google.",
      ),
    );
  }

  const busy = isSubmitting || redirectingGoogle || verifyingOtp || resendingOtp;

  const field = (invalid: boolean) =>
    cn(
      // 16px on phones: iOS Safari zooms into inputs smaller than that on focus.
      "h-11 w-full rounded-lg border bg-white/80 pl-9 text-[16px] text-[#1D1D1F] placeholder:text-black/35 shadow-xs transition sm:h-10 sm:text-[13.5px]",
      "focus:bg-white disabled:cursor-not-allowed disabled:opacity-60",
      invalid ? "border-[#FF3B30] focus:border-[#FF3B30] focus:shadow-[0_0_0_3px_rgba(255,59,48,0.2)]" : "border-black/[0.12]",
    );
  const secondaryBtn = cn(
    "inline-flex h-10 w-full items-center justify-center gap-2 rounded-lg border border-black/[0.1] bg-white/80 px-4 text-[13.5px] font-medium text-[#1D1D1F]",
    "shadow-xs transition hover:bg-white disabled:cursor-not-allowed disabled:opacity-60",
  );

  if (otpChallenge) {
    return (
      <div className="w-full">
        <ProvioBrandHeader
          showIcon={false}
          title={t("Verifikasi Perangkat Baru", "New Device Verification")}
          subtitle={
            isEN
              ? `Enter the 6-digit OTP code sent to ${otpChallenge.maskedEmail}.`
              : `Masukkan 6 digit kode OTP yang dikirim ke ${otpChallenge.maskedEmail}.`
          }
        />

        <div className="mt-4 rounded-xl border border-[#BFDBFE] bg-[#EFF6FF]/90 px-3.5 py-3 text-[12.5px] text-[#1E3A8A]">
          <div className="flex items-start gap-2.5">
            <ShieldCheck className="mt-0.5 h-4 w-4 shrink-0 text-[#007AFF]" />
            <div>
              <p className="font-semibold">{t("Login dari perangkat berbeda terdeteksi", "Sign-in from a new device detected")}</p>
              <p className="mt-0.5 text-[12px] text-[#1E40AF]/90">
                {t("Perangkat", "Device")}: <strong>{otpChallenge.deviceLabel}</strong> · {t("Pengirim", "Sender")}:{" "}
                <span className="font-mono">noreply@provio.co.id</span>
              </p>
            </div>
          </div>
        </div>

        {(serverError || providerNotice) && (
          <div className="mt-4 space-y-2">
            {serverError && <Alert tone="error">{serverError}</Alert>}
            {providerNotice && <Alert tone="info">{providerNotice}</Alert>}
          </div>
        )}

        <form onSubmit={handleVerifyOtp} className="mt-4 space-y-3.5" noValidate>
          <div>
            <label htmlFor="otp-code" className="mb-1 block text-[12px] font-medium text-[#6E6E73]">
              {t("Kode OTP 6 Digit", "6-Digit OTP Code")}
            </label>
            <div className="relative">
              <KeyRound
                className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-black/40"
                strokeWidth={1.9}
                aria-hidden="true"
              />
              <input
                id="otp-code"
                type="text"
                inputMode="numeric"
                autoComplete="one-time-code"
                maxLength={6}
                autoFocus
                placeholder="000000"
                value={otpCode}
                onChange={(e) => setOtpCode(e.target.value.replace(/\D/g, "").slice(0, 6))}
                disabled={busy}
                className={cn(
                  field(false),
                  "pr-3 font-mono text-[18px] font-bold tracking-[0.35em] sm:text-[17px]",
                )}
              />
            </div>
          </div>

          <label className="inline-flex cursor-pointer items-center gap-2 pt-0.5 select-none">
            <input
              type="checkbox"
              checked={trustThisDevice}
              onChange={(e) => setTrustThisDevice(e.target.checked)}
              disabled={busy}
              className="h-3.5 w-3.5 rounded-[4px]"
            />
            <span className="text-[12.5px] text-[#1D1D1F]">
              {t("Percayai perangkat ini selama 90 hari", "Trust this device for 90 days")}
            </span>
          </label>

          <button
            type="submit"
            disabled={busy || otpCode.length !== 6}
            className={cn(
              "inline-flex h-10 w-full items-center justify-center gap-2 rounded-lg bg-[#007AFF] px-4 text-[14px] font-semibold text-white",
              "shadow-[0_1px_2px_rgba(0,0,0,0.1),inset_0_1px_0_rgba(255,255,255,0.18)] transition hover:bg-[#0070EB] active:bg-[#0062CC]",
              "disabled:cursor-not-allowed disabled:opacity-60",
            )}
          >
            {verifyingOtp ? (
              <LoaderCircle className="h-4 w-4 animate-spin" aria-hidden="true" />
            ) : (
              <ArrowRight className="h-4 w-4" strokeWidth={2.3} aria-hidden="true" />
            )}
            <span>{t("Verifikasi & Masuk", "Verify & Sign In")}</span>
          </button>

          <div className="flex items-center justify-between pt-1 text-[12.5px]">
            <button
              type="button"
              disabled={busy}
              onClick={() => {
                setOtpChallenge(null);
                setOtpCode("");
                setServerError(null);
                setProviderNotice(null);
              }}
              className="inline-flex items-center gap-1 font-medium text-[#6E6E73] hover:text-[#1D1D1F] disabled:opacity-50"
            >
              <ArrowLeft className="h-3.5 w-3.5" />
              <span>{t("Kembali", "Back")}</span>
            </button>

            <button
              type="button"
              disabled={busy || resendCooldown > 0}
              onClick={() => void handleResendOtp()}
              className="inline-flex items-center gap-1 font-medium text-[#007AFF] hover:underline disabled:cursor-not-allowed disabled:text-[#94A3B8] disabled:no-underline"
            >
              <RefreshCw className={cn("h-3.5 w-3.5", resendingOtp && "animate-spin")} />
              <span>
                {resendCooldown > 0
                  ? isEN
                    ? `Resend (${resendCooldown}s)`
                    : `Kirim ulang (${resendCooldown}d)`
                  : t("Kirim ulang OTP", "Resend OTP")}
              </span>
            </button>
          </div>
        </form>
      </div>
    );
  }

  return (
    <div className="w-full">
      <ProvioBrandHeader
        showIcon={false}
        title={t("Masuk ke PROViO", "Sign In to PROViO")}
        subtitle={t(
          "Akses aman dan terpadu untuk operasional, pengadaan, dan analitik bisnis Anda.",
          "Secure, unified access to your operations, procurement, and business analytics.",
        )}
      />

      {/* Feedback banners */}
      {(oauthError || serverError || providerNotice || resetSuccess || loginCooldown > 0) && (
        <div className="mt-5 space-y-2">
          {resetSuccess && !serverError && !oauthError && (
            <Alert tone="success">
              {t(
                "Kata sandi berhasil diperbarui! Silakan masuk dengan kata sandi baru Anda.",
                "Password updated successfully! Please sign in with your new password.",
              )}
            </Alert>
          )}
          {loginCooldown > 0 && (
            <div
              role="alert"
              className="flex items-center gap-2.5 rounded-xl border border-[#FDE68A] bg-[#FFFBEB] px-3.5 py-2.5 text-[12.5px] font-medium text-[#92400E]"
            >
              <Timer className="h-4 w-4 shrink-0 text-[#D97706]" />
              <span>
                {t("Cooldown keamanan aktif. Coba masuk kembali dalam", "Security cooldown active. Try signing in again in")}{" "}
                <strong className="font-mono font-bold text-[#B45309]">{formatCooldownTimer(loginCooldown, isEN)}</strong>.
              </span>
            </div>
          )}
          {oauthError && <Alert tone="error">{oauthError}</Alert>}
          {serverError && <Alert tone="error">{serverError}</Alert>}
          {providerNotice && <Alert tone="info">{providerNotice}</Alert>}
        </div>
      )}

      {/* Credentials Form */}
      <form onSubmit={handleSubmit(onSubmit)} className="mt-5 space-y-3" noValidate>
        <div>
          <label htmlFor="email" className="mb-1 block text-[12px] font-medium text-[#6E6E73]">
            {t("Email atau username", "Email or username")}
          </label>
          <div className="relative">
            <Mail
              className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-black/40"
              strokeWidth={1.9}
              aria-hidden="true"
            />
            <input
              id="email"
              type="text"
              inputMode="text"
              autoComplete="username"
              placeholder={t("nama@perusahaan.com atau username", "name@company.com or username")}
              aria-invalid={!!errors.email}
              disabled={busy}
              className={cn(field(!!errors.email), "pr-3")}
              {...register("email")}
            />
          </div>
          {errors.email && (
            <p className="mt-1 text-[11.5px] font-medium text-[#FF3B30]" role="alert">
              {errors.email.message}
            </p>
          )}
        </div>

        <div>
          <div className="mb-1 flex items-center justify-between">
            <label htmlFor="password" className="block text-[12px] font-medium text-[#6E6E73]">
              {t("Kata sandi", "Password")}
            </label>
            <Link href="/forgot-password" className="text-[12px] font-medium text-[#007AFF] hover:underline">
              {t("Lupa kata sandi?", "Forgot password?")}
            </Link>
          </div>
          <div className="relative">
            <Lock
              className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-black/40"
              strokeWidth={1.9}
              aria-hidden="true"
            />
            <input
              id="password"
              type={showPassword ? "text" : "password"}
              autoComplete="current-password"
              placeholder={t("Kata sandi", "Password")}
              aria-invalid={!!errors.password}
              disabled={busy}
              className={cn(field(!!errors.password), "pr-10")}
              {...register("password")}
            />
            <button
              type="button"
              onClick={() => setShowPassword((prev) => !prev)}
              aria-label={
                showPassword
                  ? t("Sembunyikan kata sandi", "Hide password")
                  : t("Tampilkan kata sandi", "Show password")
              }
              className="absolute top-1/2 right-1.5 flex h-7 w-7 -translate-y-1/2 items-center justify-center rounded-md text-black/40 transition hover:bg-black/[0.05] hover:text-black/70"
            >
              {showPassword ? (
                <Eye className="h-4 w-4" strokeWidth={1.9} aria-hidden="true" />
              ) : (
                <EyeOff className="h-4 w-4" strokeWidth={1.9} aria-hidden="true" />
              )}
            </button>
          </div>
          {errors.password && (
            <p className="mt-1 text-[11.5px] font-medium text-[#FF3B30]" role="alert">
              {errors.password.message}
            </p>
          )}
        </div>

        {captchaRequired && (
          <VisualCaptchaBox
            nonce={captchaNonce}
            picked={captchaPicked}
            onTogglePick={(idx) => {
              setCaptchaError(null);
              setCaptchaPicked((prev) => (prev.includes(idx) ? prev.filter((x) => x !== idx) : [...prev, idx]));
            }}
            onRefresh={() => refreshCaptcha(null)}
            onLoaded={(ch) => {
              setCaptchaChallenge(ch);
              setCaptchaPicked([]);
            }}
            errorMessage={captchaError}
            shake={captchaShake}
            disabled={busy}
          />
        )}

        <label className="inline-flex cursor-pointer items-center gap-2 pt-0.5 select-none">
          <input
            type="checkbox"
            checked={rememberMe}
            onChange={(e) => setRememberMe(e.target.checked)}
            disabled={busy}
            className="h-3.5 w-3.5 rounded-[4px]"
          />
          <span className="text-[12.5px] text-[#1D1D1F]">{t("Ingat saya di perangkat ini", "Remember me on this device")}</span>
        </label>

        <button
          type="submit"
          disabled={busy || loginCooldown > 0}
          className={cn(
            "inline-flex h-10 w-full items-center justify-center gap-2 rounded-lg bg-[#007AFF] px-4 text-[14px] font-semibold text-white",
            "shadow-[0_1px_2px_rgba(0,0,0,0.1),inset_0_1px_0_rgba(255,255,255,0.18)] transition hover:bg-[#0070EB] active:bg-[#0062CC]",
            "disabled:cursor-not-allowed disabled:opacity-60",
          )}
        >
          {isSubmitting ? (
            <LoaderCircle className="h-4 w-4 animate-spin" aria-hidden="true" />
          ) : loginCooldown > 0 ? (
            <Timer className="h-4 w-4" aria-hidden="true" />
          ) : (
            <ArrowRight className="h-4 w-4" strokeWidth={2.3} aria-hidden="true" />
          )}
          <span>
            {loginCooldown > 0
              ? isEN
                ? `Wait ${formatCooldownTimer(loginCooldown, true)}...`
                : `Tunggu ${formatCooldownTimer(loginCooldown, false)}...`
              : t("Masuk", "Sign In")}
          </span>
        </button>
      </form>

      {/* Divider */}
      <div className="my-4 flex items-center gap-3" role="separator">
        <div className="h-px flex-1 bg-black/[0.08]" />
        <span className="text-[11.5px] text-black/40">{t("atau", "or")}</span>
        <div className="h-px flex-1 bg-black/[0.08]" />
      </div>

      {/* Single sign-on */}
      <div className="grid grid-cols-2 gap-2">
        <button
          type="button"
          onClick={signInWithGoogle}
          disabled={busy}
          className={secondaryBtn}
          aria-label={t("Lanjutkan dengan Google", "Continue with Google")}
        >
          {redirectingGoogle ? (
            <LoaderCircle className="h-4 w-4 animate-spin text-[#007AFF]" aria-hidden="true" />
          ) : (
            <GoogleMark />
          )}
          <span>Google</span>
        </button>

        <button
          type="button"
          onClick={signInWithMicrosoft}
          disabled={busy}
          className={secondaryBtn}
          aria-label={t("Lanjutkan dengan Microsoft", "Continue with Microsoft")}
        >
          <MicrosoftMark />
          <span>Microsoft</span>
        </button>
      </div>

      <p className="mt-5 text-center text-[12.5px] text-[#6E6E73]">
        {t("Belum punya akun?", "Don't have an account?")}{" "}
        <Link href="/register" className="font-medium text-[#007AFF] hover:underline">
          {t("Daftar sekarang", "Sign up now")}
        </Link>
      </p>
    </div>
  );
}
