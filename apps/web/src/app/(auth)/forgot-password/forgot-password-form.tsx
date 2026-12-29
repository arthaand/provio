"use client";

import {
  ArrowLeft,
  ArrowRight,
  Check,
  CheckCircle2,
  Eye,
  EyeOff,
  KeyRound,
  LoaderCircle,
  Lock,
  Mail,
  MailCheck,
  RefreshCw,
  ShieldCheck,
} from "lucide-react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import { Alert } from "@/components/ui/alert";
import { ApiError, api } from "@/lib/api/client";
import { sendEncryptedAuthRequest } from "@/lib/auth/payload-crypto";
import { cn } from "@/lib/utils/format";
import { ProvioBrandHeader } from "../_components/auth-scene";
import { VisualCaptchaBox, type CaptchaChallengeData } from "../_components/visual-captcha-box";

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const RESEND_COOLDOWN_S = 60;

type ForgotResponse = {
  sent: boolean;
  masked_email?: string;
  expires_in_seconds?: number;
  resend_after_seconds?: number;
  captcha_required?: boolean;
  message?: string;
};

type InspectResetResponse = {
  valid: boolean;
  masked_email: string;
  expires_at: string;
  expires_in_seconds: number;
};

function evaluatePasswordStrength(pw: string) {
  const rules = [
    { key: "len", label: "Minimal 12 karakter", pass: pw.length >= 12 },
    {
      key: "case",
      label: "Huruf besar & kecil (A–z)",
      pass: /[A-Z]/.test(pw) && /[a-z]/.test(pw),
    },
    { key: "digit", label: "Angka (0–9)", pass: /[0-9]/.test(pw) },
    { key: "symbol", label: "Simbol (!@#$%^&*)", pass: /[^A-Za-z0-9\s]/.test(pw) },
  ];
  const score = rules.filter((r) => r.pass).length;
  const allPassed = score === rules.length;
  return { rules, score, allPassed };
}

export function ForgotPasswordForm() {
  const searchParams = useSearchParams();
  const token = (searchParams.get("token") ?? "").trim();
  const isResetMode = token.length > 0;

  // Step 1 & 2 state (Request reset link)
  const [email, setEmail] = useState("");
  const [sent, setSent] = useState(false);
  const [maskedEmail, setMaskedEmail] = useState("");
  const [cooldown, setCooldown] = useState(0);

  // Visual CAPTCHA state for repeated forgot-password submissions
  const [captchaRequired, setCaptchaRequired] = useState(false);
  const [captchaChallenge, setCaptchaChallenge] = useState<CaptchaChallengeData | null>(null);
  const [captchaPicked, setCaptchaPicked] = useState<number[]>([]);
  const [captchaNonce, setCaptchaNonce] = useState(0);
  const [captchaError, setCaptchaError] = useState<string | null>(null);
  const [captchaShake, setCaptchaShake] = useState(false);

  // Step 3 state (Set new password from ?token=...)
  const [inspecting, setInspecting] = useState(isResetMode);
  const [linkExpired, setLinkExpired] = useState(false);
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [done, setDone] = useState(false);

  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (cooldown <= 0) return;
    const t = window.setInterval(() => {
      setCooldown((c) => (c > 0 ? c - 1 : 0));
    }, 1000);
    return () => window.clearInterval(t);
  }, [cooldown]);

  // Verify reset token validity immediately when opened with ?token=...
  useEffect(() => {
    if (!isResetMode) {
      setInspecting(false);
      setLinkExpired(false);
      return;
    }
    let cancelled = false;
    setInspecting(true);
    setError(null);
    setLinkExpired(false);

    api<InspectResetResponse>("/auth/password/reset/inspect", {
      method: "GET",
      query: { token },
    })
      .then((res) => {
        if (cancelled) return;
        if (res?.valid) {
          setMaskedEmail(res.masked_email || "");
        } else {
          setLinkExpired(true);
        }
      })
      .catch((err) => {
        if (cancelled) return;
        setLinkExpired(true);
        if (err instanceof ApiError) {
          setError(err.message);
        } else {
          setError("Tautan reset kata sandi ini sudah tidak berlaku atau sudah pernah dipakai.");
        }
      })
      .finally(() => {
        if (!cancelled) setInspecting(false);
      });

    return () => {
      cancelled = true;
    };
  }, [isResetMode, token]);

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

  async function handleRequestReset(e?: React.FormEvent) {
    e?.preventDefault();
    if (loading || cooldown > 0) return;
    setError(null);
    setCaptchaError(null);

    const normalized = email.trim().toLowerCase();
    if (!EMAIL_RE.test(normalized)) {
      setError("Masukkan alamat email akun PROViO yang valid.");
      return;
    }
    if (captchaRequired && (!captchaChallenge?.token || captchaPicked.length === 0)) {
      triggerCaptchaShake();
      setCaptchaError("Pilih semua gambar yang sesuai terlebih dahulu.");
      return;
    }

    setLoading(true);
    try {
      const payload: Record<string, unknown> = { email: normalized };
      if (captchaRequired && captchaChallenge?.token) {
        payload.captcha_token = captchaChallenge.token;
        payload.captcha_answer = [...captchaPicked].sort((a, b) => a - b);
      }

      const res = await sendEncryptedAuthRequest<ForgotResponse>("/auth/password/forgot", payload);
      setSent(true);
      setMaskedEmail(res?.masked_email || normalized);
      setCooldown(res?.resend_after_seconds ?? RESEND_COOLDOWN_S);
      if (res?.captcha_required) {
        if (captchaRequired) refreshCaptcha(null);
        else setCaptchaRequired(true);
      }
    } catch (err) {
      if (err instanceof ApiError) {
        const det = err.details ?? {};
        const needCaptcha = Boolean(det.captcha_required);
        const retrySec = typeof det.retry_after_seconds === "number" ? det.retry_after_seconds : 0;

        if (det.field === "captcha" || err.code.startsWith("captcha_")) {
          triggerCaptchaShake();
          if (captchaRequired) refreshCaptcha(err.message);
          else {
            setCaptchaRequired(true);
            setCaptchaError(err.message);
          }
          setLoading(false);
          return;
        }
        if (needCaptcha) {
          if (captchaRequired) refreshCaptcha(null);
          else setCaptchaRequired(true);
        }
        if (retrySec > 0) {
          setCooldown(retrySec);
        }
        setError(err.message);
      } else {
        setError("Permintaan reset kata sandi belum berhasil. Silakan coba lagi.");
      }
    } finally {
      setLoading(false);
    }
  }

  const strength = useMemo(() => evaluatePasswordStrength(newPassword), [newPassword]);
  const mismatch = Boolean(confirmPassword) && confirmPassword !== newPassword;

  async function handleConfirmReset(e: React.FormEvent) {
    e.preventDefault();
    if (loading) return;
    setError(null);

    if (!strength.allPassed) {
      const missing = strength.rules
        .filter((r) => !r.pass)
        .map((r) => r.label)
        .join(", ");
      setError(`Kata sandi belum memenuhi syarat: ${missing}.`);
      return;
    }
    if (newPassword !== confirmPassword) {
      setError("Konfirmasi kata sandi belum sama dengan kata sandi baru.");
      return;
    }

    setLoading(true);
    try {
      await sendEncryptedAuthRequest("/auth/password/reset", {
        token,
        new_password: newPassword,
      });
      setNewPassword("");
      setConfirmPassword("");
      setDone(true);
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.code === "reset_token_expired" || err.status === 410) {
          setLinkExpired(true);
        }
        setError(err.message);
      } else {
        setError("Kata sandi belum berhasil diperbarui. Silakan coba lagi.");
      }
    } finally {
      setLoading(false);
    }
  }

  // 0: input email · 1: email sent · 2: set new password · 3: done
  const activeStep = isResetMode ? (done ? 3 : 2) : sent ? 1 : 0;

  const header = isResetMode
    ? done
      ? {
          title: "Kata Sandi Diperbarui",
          subtitle: "Akun Anda sudah diamankan dengan kata sandi baru dan seluruh sesi lama telah dikeluarkan.",
        }
      : {
          title: "Buat Kata Sandi Baru",
          subtitle: maskedEmail
            ? `Atur kata sandi baru untuk akun ${maskedEmail}.`
            : "Gunakan kata sandi yang kuat dan belum pernah dipakai sebelumnya.",
        }
    : sent
      ? {
          title: "Cek Email Anda",
          subtitle: "Tautan sekali pakai untuk mengatur ulang kata sandi telah dikirim (berlaku 15 menit).",
        }
      : {
          title: "Lupa kata sandi?",
          subtitle: "Masukkan email akun PROViO Anda. Kami akan mengirim tautan aman untuk mengatur ulang kata sandi.",
        };

  const steps = [
    { label: "Email Akun", Icon: Mail },
    { label: "Cek Email", Icon: MailCheck },
    { label: "Sandi Baru", Icon: KeyRound },
  ];

  const fieldCls = (invalid = false) =>
    cn(
      "h-11 w-full rounded-lg border bg-white/85 pl-9 text-[16px] text-[#1D1D1F] placeholder:text-black/35 shadow-xs transition sm:h-10 sm:text-[13.5px]",
      "focus:bg-white disabled:cursor-not-allowed disabled:opacity-60",
      invalid
        ? "border-[#FF3B30] focus:border-[#FF3B30] focus:shadow-[0_0_0_3px_rgba(255,59,48,0.2)]"
        : "border-black/[0.12] focus:border-[#007AFF]",
    );

  return (
    <div className="w-full">
      <ProvioBrandHeader showIcon={false} title={header.title} subtitle={header.subtitle} />

      {/* 3-Step Recovery Progress Indicator (Modeled on Loopa Seller) */}
      <ol
        aria-label="Langkah pemulihan kata sandi"
        className="mt-4 grid grid-cols-3 gap-1.5 rounded-xl border border-black/[0.07] bg-white/60 p-1.5 text-[11px] font-semibold"
      >
        {steps.map(({ label }, i) => {
          const isDone = i < activeStep;
          const isActive = i === activeStep;
          return (
            <li
              key={label}
              className={cn(
                "flex items-center justify-center gap-1.5 rounded-lg px-2 py-1.5 transition",
                isDone && "bg-[#ECFDF5] text-[#059669]",
                isActive && "bg-[#007AFF] text-white shadow-2xs",
                !isDone && !isActive && "text-[#6E6E73]",
              )}
            >
              <span
                className={cn(
                  "flex h-4 w-4 shrink-0 items-center justify-center rounded-full text-[10px] font-bold",
                  isDone && "bg-[#059669] text-white",
                  isActive && "bg-white/20 text-white",
                  !isDone && !isActive && "bg-black/[0.07] text-[#6E6E73]",
                )}
              >
                {isDone ? <Check className="h-2.5 w-2.5" strokeWidth={3} /> : i + 1}
              </span>
              <span className="truncate">{label}</span>
            </li>
          );
        })}
      </ol>

      {error && (
        <div className="mt-4 text-left">
          <Alert tone="error">{error}</Alert>
        </div>
      )}

      {/* ===================================================================== */}
      {/* MODE B: RESET PASSWORD WITH ?token=...                                */}
      {/* ===================================================================== */}
      {isResetMode ? (
        inspecting ? (
          <div className="mt-6 flex flex-col items-center gap-2.5 py-6 text-center">
            <LoaderCircle className="h-6 w-6 animate-spin text-[#007AFF]" />
            <p className="text-[13px] font-medium text-[#6E6E73]">Memverifikasi tautan pemulihan kata sandi...</p>
          </div>
        ) : done ? (
          <div className="mt-5 space-y-4 text-center">
            <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-2xl bg-[#ECFDF5] text-[#059669]">
              <CheckCircle2 className="h-6 w-6" />
            </div>
            <p className="text-[13px] leading-relaxed text-[#3A3A3C]">
              Kata sandi akun PROViO Anda telah diperbarui. Silakan masuk kembali menggunakan kata sandi baru Anda.
            </p>
            <Link
              href="/login?reset=success"
              className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-lg bg-[#007AFF] px-4 text-[14px] font-semibold text-white shadow-xs transition hover:bg-[#0070EB]"
            >
              <span>Masuk ke PROViO</span>
              <ArrowRight className="h-4 w-4" />
            </Link>
          </div>
        ) : linkExpired ? (
          <div className="mt-5 space-y-3">
            <Link
              href="/forgot-password"
              className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-lg bg-[#007AFF] px-4 text-[13.5px] font-semibold text-white shadow-xs transition hover:bg-[#0070EB]"
            >
              <RefreshCw className="h-4 w-4" />
              <span>Minta Tautan Reset Baru</span>
            </Link>
            <Link
              href="/login"
              className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-lg border border-black/[0.1] bg-white/80 px-4 text-[13.5px] font-medium text-[#1D1D1F] shadow-xs transition hover:bg-white"
            >
              <ArrowLeft className="h-4 w-4" />
              <span>Kembali ke Halaman Masuk</span>
            </Link>
          </div>
        ) : (
          <form onSubmit={handleConfirmReset} className="mt-5 space-y-3.5 text-left" noValidate>
            <div>
              <label htmlFor="new-password" className="mb-1 block text-[12px] font-medium text-[#6E6E73]">
                Kata sandi baru
              </label>
              <div className="relative">
                <Lock className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-black/40" />
                <input
                  id="new-password"
                  type={showPassword ? "text" : "password"}
                  autoComplete="new-password"
                  placeholder="Minimal 12 karakter"
                  maxLength={128}
                  value={newPassword}
                  onChange={(e) => setNewPassword(e.target.value)}
                  disabled={loading}
                  className={cn(fieldCls(false), "pr-10")}
                  required
                />
                <button
                  type="button"
                  onClick={() => setShowPassword((v) => !v)}
                  aria-label={showPassword ? "Sembunyikan kata sandi" : "Tampilkan kata sandi"}
                  className="absolute top-1/2 right-1.5 flex h-7 w-7 -translate-y-1/2 items-center justify-center rounded-md text-black/40 hover:bg-black/[0.05] hover:text-black/70"
                >
                  {showPassword ? <Eye className="h-4 w-4" /> : <EyeOff className="h-4 w-4" />}
                </button>
              </div>

              {/* 4-bar Password Strength Indicator (Modeled on Loopa Seller) */}
              <div className="mt-2.5 space-y-2 rounded-xl border border-black/[0.07] bg-white/70 p-2.5">
                <div className="grid grid-cols-4 gap-1" aria-hidden="true">
                  {[1, 2, 3, 4].map((idx) => (
                    <span
                      key={idx}
                      className={cn(
                        "h-1.5 rounded-full transition-colors",
                        strength.score >= idx
                          ? strength.score <= 2
                            ? "bg-[#F59E0B]"
                            : strength.score === 3
                              ? "bg-[#3B82F6]"
                              : "bg-[#10B981]"
                          : "bg-black/[0.08]",
                      )}
                    />
                  ))}
                </div>
                <ul className="grid grid-cols-2 gap-1 text-[11px]">
                  {strength.rules.map((r) => (
                    <li
                      key={r.key}
                      className={cn(
                        "flex items-center gap-1.5",
                        r.pass ? "font-semibold text-[#059669]" : "text-[#6E6E73]",
                      )}
                    >
                      <span
                        className={cn(
                          "flex h-3.5 w-3.5 shrink-0 items-center justify-center rounded-full text-[9px]",
                          r.pass ? "bg-[#10B981] text-white" : "bg-black/[0.08]",
                        )}
                      >
                        {r.pass ? "✓" : ""}
                      </span>
                      <span>{r.label}</span>
                    </li>
                  ))}
                </ul>
              </div>
            </div>

            <div>
              <label htmlFor="confirm-password" className="mb-1 block text-[12px] font-medium text-[#6E6E73]">
                Ulangi kata sandi baru
              </label>
              <div className="relative">
                <Lock className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-black/40" />
                <input
                  id="confirm-password"
                  type={showPassword ? "text" : "password"}
                  autoComplete="new-password"
                  placeholder="Ketik ulang kata sandi baru"
                  maxLength={128}
                  value={confirmPassword}
                  onChange={(e) => setConfirmPassword(e.target.value)}
                  disabled={loading}
                  aria-invalid={mismatch}
                  className={cn(fieldCls(mismatch), "pr-3")}
                  required
                />
              </div>
              {mismatch && (
                <p className="mt-1 text-[11.5px] font-medium text-[#FF3B30]">
                  Konfirmasi kata sandi belum sama.
                </p>
              )}
            </div>

            <button
              type="submit"
              disabled={loading || !strength.allPassed || mismatch || !confirmPassword}
              className={cn(
                "inline-flex h-10 w-full items-center justify-center gap-2 rounded-lg bg-[#007AFF] px-4 text-[14px] font-semibold text-white",
                "shadow-xs transition hover:bg-[#0070EB] disabled:cursor-not-allowed disabled:opacity-60",
              )}
            >
              {loading ? <LoaderCircle className="h-4 w-4 animate-spin" /> : <KeyRound className="h-4 w-4" />}
              <span>{loading ? "Menyimpan..." : "Simpan Kata Sandi Baru"}</span>
            </button>
          </form>
        )
      ) : sent ? (
        /* ===================================================================== */
        /* MODE A - STEP 2: EMAIL SENT + 60s RESEND COOLDOWN                     */
        /* ===================================================================== */
        <div className="mt-5 space-y-3.5 text-left">
          <div className="rounded-xl border border-[#BFDBFE] bg-[#EFF6FF]/90 p-3.5 text-[12.5px] leading-relaxed text-[#1E3A8A]">
            <p className="font-semibold">
              Tautan pemulihan dikirim ke <span className="font-mono font-bold">{maskedEmail || email}</span>
            </p>
            <p className="mt-1 text-[12px] text-[#1E40AF]">
              Periksa kotak masuk (atau folder Spam/Promosi). Tautan hanya berlaku <strong>15 menit</strong> dan sekali pakai.
            </p>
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
              disabled={loading}
            />
          )}

          <button
            type="button"
            disabled={loading || cooldown > 0}
            onClick={() => void handleRequestReset()}
            className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-lg border border-black/[0.1] bg-white/85 px-4 text-[13.5px] font-semibold text-[#1D1D1F] shadow-xs transition hover:bg-white disabled:cursor-not-allowed disabled:opacity-60"
          >
            <RefreshCw className={cn("h-4 w-4", loading && "animate-spin")} />
            <span>
              {cooldown > 0 ? `Kirim ulang dalam ${cooldown}d` : "Kirim Ulang Tautan"}
            </span>
          </button>

          <div className="flex items-center justify-between pt-1 text-[12px]">
            <button
              type="button"
              onClick={() => {
                setSent(false);
                setError(null);
              }}
              className="font-medium text-[#007AFF] hover:underline"
            >
              Ganti alamat email
            </button>
            <Link href="/login" className="inline-flex items-center gap-1 font-medium text-[#6E6E73] hover:text-[#1D1D1F]">
              <ArrowLeft className="h-3.5 w-3.5" />
              <span>Ke halaman masuk</span>
            </Link>
          </div>
        </div>
      ) : (
        /* ===================================================================== */
        /* MODE A - STEP 1: ENTER EMAIL + CAPTCHA / RATE LIMIT                   */
        /* ===================================================================== */
        <form onSubmit={handleRequestReset} className="mt-5 space-y-3.5 text-left" noValidate>
          <div>
            <label htmlFor="reset-email" className="mb-1 block text-[12px] font-medium text-[#6E6E73]">
              Email akun terdaftar
            </label>
            <div className="relative">
              <Mail className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-black/40" />
              <input
                id="reset-email"
                type="email"
                inputMode="email"
                autoComplete="email"
                placeholder="nama@perusahaan.com"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                disabled={loading}
                className={cn(fieldCls(false), "pr-3")}
                required
              />
            </div>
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
              disabled={loading}
            />
          )}

          <button
            type="submit"
            disabled={loading || cooldown > 0}
            className={cn(
              "inline-flex h-10 w-full items-center justify-center gap-2 rounded-lg bg-[#007AFF] px-4 text-[14px] font-semibold text-white",
              "shadow-xs transition hover:bg-[#0070EB] disabled:cursor-not-allowed disabled:opacity-60",
            )}
          >
            {loading ? <LoaderCircle className="h-4 w-4 animate-spin" /> : <ArrowRight className="h-4 w-4" />}
            <span>
              {loading
                ? "Mengirim tautan..."
                : cooldown > 0
                  ? `Tunggu ${cooldown}d...`
                  : "Kirim Tautan Reset Kata Sandi"}
            </span>
          </button>

          <div className="flex items-center gap-2 rounded-xl border border-black/[0.06] bg-white/60 px-3 py-2 text-[11.5px] text-[#6E6E73]">
            <ShieldCheck className="h-4 w-4 shrink-0 text-[#007AFF]" />
            <span>Tim PROViO tidak pernah meminta kata sandi atau tautan reset Anda.</span>
          </div>

          <Link
            href="/login"
            className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-lg border border-black/[0.1] bg-white/80 px-4 text-[13.5px] font-medium text-[#1D1D1F] shadow-xs transition hover:bg-white"
          >
            <ArrowLeft className="h-4 w-4" aria-hidden="true" />
            <span>Kembali ke halaman masuk</span>
          </Link>
        </form>
      )}
    </div>
  );
}
