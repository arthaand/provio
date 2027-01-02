"use client";

import { InstallAppItem } from "@/features/pwa/pwa";
import { useLocale } from "@/lib/i18n";
import { ArrowLeft, Eye, EyeOff, KeyRound, Mail, ShieldCheck } from "lucide-react";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { api } from "@/lib/api/client";
import { sendEncryptedAuthRequest } from "@/lib/auth/payload-crypto";
import { boErrorMessage, passwordProblem } from "@/features/backoffice/api";

function safeNext(raw: string | null): string {
  return raw && raw.startsWith("/backoffice/") && !raw.startsWith("//") && !raw.startsWith("/backoffice/login")
    ? raw
    : "/backoffice/dashboard";
}

function LoginForm() {
  const router = useRouter();
  const params = useSearchParams();
  const next = safeNext(params.get("next"));
  const resetToken = params.get("reset") || "";

  const [mode, setMode] = useState<"login" | "forgot" | "reset">(resetToken ? "reset" : "login");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [show, setShow] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (resetToken) setMode("reset");
  }, [resetToken]);

  // Already signed in: go straight to the panel.
  useEffect(() => {
    if (resetToken) return;
    api("/backoffice/auth/me")
      .then(() => router.replace(next))
      .catch(() => {});
  }, [router, next, resetToken]);

  async function submitLogin(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    setInfo(null);
    setLoading(true);
    try {
      await sendEncryptedAuthRequest("/backoffice/auth/login", { email: email.trim(), password });
      router.replace(next);
    } catch (err) {
      setError(boErrorMessage(err));
      setLoading(false);
    }
  }

  async function submitForgot(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    setInfo(null);
    setLoading(true);
    try {
      const res = await api<{ message: string }>("/backoffice/auth/forgot-password", {
        method: "POST",
        body: { email: email.trim() },
      });
      setInfo(res.message || "Jika email terdaftar, tautan reset password telah dikirim.");
    } catch (err) {
      setError(boErrorMessage(err));
    } finally {
      setLoading(false);
    }
  }

  async function submitReset(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    setInfo(null);
    if (newPassword !== confirmPassword) {
      setError("Password baru dan konfirmasi tidak cocok.");
      return;
    }
    const prob = passwordProblem(newPassword);
    if (prob) {
      setError(prob);
      return;
    }
    setLoading(true);
    try {
      const res = await api<{ message: string }>("/backoffice/auth/reset-password", {
        method: "POST",
        body: { token: resetToken, new_password: newPassword },
      });
      setInfo(res.message || "Password berhasil diperbarui. Silakan masuk kembali.");
      setNewPassword("");
      setConfirmPassword("");
      setMode("login");
      router.replace("/backoffice/login");
    } catch (err) {
      setError(boErrorMessage(err));
    } finally {
      setLoading(false);
    }
  }

  return (
    <div className="relative flex min-h-screen items-center justify-center overflow-hidden bg-[#f5f5f7] px-4 py-10">
      <div className="pointer-events-none absolute -top-40 -right-32 h-[460px] w-[460px] rounded-full bg-[#c7d2fe] opacity-50 blur-[120px]" />
      <div className="pointer-events-none absolute -bottom-48 -left-40 h-[520px] w-[520px] rounded-full bg-[#bfdbfe] opacity-50 blur-[130px]" />

      <div className="relative z-10 w-full max-w-[420px] rounded-3xl border border-white/80 bg-white/90 p-8 shadow-[0_20px_40px_rgba(15,23,42,0.06)] backdrop-blur-2xl sm:p-10">
        <div className="mb-7 text-center">
          <span className="mx-auto mb-4 flex h-14 w-14 items-center justify-center rounded-2xl bg-gradient-to-br from-[#5856d6] to-[#007aff] text-white shadow-lg shadow-indigo-500/20">
            <ShieldCheck className="h-7 w-7" />
          </span>
          <h1 className="text-[24px] font-bold tracking-[-0.025em] text-navy-900">PROViO Backoffice</h1>
          <p className="mt-1.5 text-[13px] text-navy-500">
            {mode === "forgot"
              ? "Masukkan email akun untuk menerima tautan reset password."
              : mode === "reset"
                ? "Buat password baru yang kuat untuk akun Anda."
                : "Khusus administrator platform. Akses tercatat di audit log."}
          </p>
        </div>

        {error && (
          <Alert tone="error" className="mb-5">
            {error}
          </Alert>
        )}
        {info && (
          <Alert tone="success" className="mb-5">
            {info}
          </Alert>
        )}

        {mode === "login" && (
          <form onSubmit={submitLogin} className="space-y-4">
            <div className="space-y-1.5">
              <label htmlFor="bo-email" className="text-[11px] font-bold tracking-[0.05em] text-navy-700 uppercase">
                Email
              </label>
              <div className="relative">
                <Mail className="pointer-events-none absolute top-1/2 left-3.5 h-4 w-4 -translate-y-1/2 text-navy-300" />
                <input
                  id="bo-email"
                  type="email"
                  autoComplete="username"
                  required
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  placeholder="nama@email.com"
                  className="h-12 w-full rounded-xl border border-slate-300 bg-white pr-3 pl-10 text-[14px] text-navy-900 placeholder:text-navy-300 focus:border-[#5856d6] focus:ring-3 focus:ring-[#5856d6]/15 focus:outline-none"
                />
              </div>
            </div>

            <div className="space-y-1.5">
              <div className="flex items-center justify-between">
                <label htmlFor="bo-password" className="text-[11px] font-bold tracking-[0.05em] text-navy-700 uppercase">
                  Password
                </label>
                <button
                  type="button"
                  onClick={() => {
                    setMode("forgot");
                    setError(null);
                    setInfo(null);
                  }}
                  className="text-[12px] font-semibold text-[#5856d6] transition hover:underline"
                >
                  Lupa password?
                </button>
              </div>
              <div className="relative">
                <KeyRound className="pointer-events-none absolute top-1/2 left-3.5 h-4 w-4 -translate-y-1/2 text-navy-300" />
                <input
                  id="bo-password"
                  type={show ? "text" : "password"}
                  autoComplete="current-password"
                  required
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="••••••••"
                  className="h-12 w-full rounded-xl border border-slate-300 bg-white pr-11 pl-10 text-[14px] text-navy-900 placeholder:text-navy-300 focus:border-[#5856d6] focus:ring-3 focus:ring-[#5856d6]/15 focus:outline-none"
                />
                <button
                  type="button"
                  onClick={() => setShow((s) => !s)}
                  aria-label={show ? "Sembunyikan password" : "Tampilkan password"}
                  className="absolute top-1/2 right-3 -translate-y-1/2 rounded p-1 text-navy-500 hover:text-navy-900"
                >
                  {show ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                </button>
              </div>
            </div>

            <Button
              type="submit"
              loading={loading}
              className="mt-2 h-12 w-full rounded-xl bg-gradient-to-br from-[#5856d6] to-[#007aff] text-[14px] font-semibold shadow-md shadow-indigo-500/20 hover:opacity-95"
            >
              {loading ? "Memverifikasi…" : "Masuk ke Backoffice"}
            </Button>
          </form>
        )}

        {mode === "forgot" && (
          <form onSubmit={submitForgot} className="space-y-4">
            <div className="space-y-1.5">
              <label htmlFor="bo-forgot-email" className="text-[11px] font-bold tracking-[0.05em] text-navy-700 uppercase">
                Email
              </label>
              <div className="relative">
                <Mail className="pointer-events-none absolute top-1/2 left-3.5 h-4 w-4 -translate-y-1/2 text-navy-300" />
                <input
                  id="bo-forgot-email"
                  type="email"
                  required
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  placeholder="nama@email.com"
                  className="h-12 w-full rounded-xl border border-slate-300 bg-white pr-3 pl-10 text-[14px] text-navy-900 placeholder:text-navy-300 focus:border-[#5856d6] focus:ring-3 focus:ring-[#5856d6]/15 focus:outline-none"
                />
              </div>
            </div>

            <Button
              type="submit"
              loading={loading}
              className="mt-2 h-12 w-full rounded-xl bg-gradient-to-br from-[#5856d6] to-[#007aff] text-[14px] font-semibold shadow-md shadow-indigo-500/20 hover:opacity-95"
            >
              {loading ? "Mengirim…" : "Kirim Tautan Reset Password"}
            </Button>

            <button
              type="button"
              onClick={() => {
                setMode("login");
                setError(null);
                setInfo(null);
              }}
              className="flex w-full items-center justify-center gap-1.5 pt-1 text-[13px] font-semibold text-navy-500 transition hover:text-navy-900"
            >
              <ArrowLeft className="h-3.5 w-3.5" />
              Kembali ke Login
            </button>
          </form>
        )}

        {mode === "reset" && (
          <form onSubmit={submitReset} className="space-y-4">
            <div className="space-y-1.5">
              <label htmlFor="bo-new-pw" className="text-[11px] font-bold tracking-[0.05em] text-navy-700 uppercase">
                Password Baru
              </label>
              <div className="relative">
                <KeyRound className="pointer-events-none absolute top-1/2 left-3.5 h-4 w-4 -translate-y-1/2 text-navy-300" />
                <input
                  id="bo-new-pw"
                  type={show ? "text" : "password"}
                  autoComplete="new-password"
                  required
                  value={newPassword}
                  onChange={(e) => setNewPassword(e.target.value)}
                  placeholder="Min. 12 karakter (A–z, 0–9, simbol)"
                  className="h-12 w-full rounded-xl border border-slate-300 bg-white pr-11 pl-10 text-[14px] text-navy-900 placeholder:text-navy-300 focus:border-[#5856d6] focus:ring-3 focus:ring-[#5856d6]/15 focus:outline-none"
                />
                <button
                  type="button"
                  onClick={() => setShow((s) => !s)}
                  aria-label={show ? "Sembunyikan password" : "Tampilkan password"}
                  className="absolute top-1/2 right-3 -translate-y-1/2 rounded p-1 text-navy-500 hover:text-navy-900"
                >
                  {show ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                </button>
              </div>
            </div>

            <div className="space-y-1.5">
              <label htmlFor="bo-confirm-pw" className="text-[11px] font-bold tracking-[0.05em] text-navy-700 uppercase">
                Konfirmasi Password Baru
              </label>
              <div className="relative">
                <KeyRound className="pointer-events-none absolute top-1/2 left-3.5 h-4 w-4 -translate-y-1/2 text-navy-300" />
                <input
                  id="bo-confirm-pw"
                  type={show ? "text" : "password"}
                  autoComplete="new-password"
                  required
                  value={confirmPassword}
                  onChange={(e) => setConfirmPassword(e.target.value)}
                  placeholder="Ulangi password baru"
                  className="h-12 w-full rounded-xl border border-slate-300 bg-white pr-3 pl-10 text-[14px] text-navy-900 placeholder:text-navy-300 focus:border-[#5856d6] focus:ring-3 focus:ring-[#5856d6]/15 focus:outline-none"
                />
              </div>
            </div>

            <Button
              type="submit"
              loading={loading}
              className="mt-2 h-12 w-full rounded-xl bg-gradient-to-br from-[#5856d6] to-[#007aff] text-[14px] font-semibold shadow-md shadow-indigo-500/20 hover:opacity-95"
            >
              {loading ? "Menyimpan…" : "Simpan Password Baru"}
            </Button>

            <button
              type="button"
              onClick={() => {
                setMode("login");
                setError(null);
                setInfo(null);
                router.replace("/backoffice/login");
              }}
              className="flex w-full items-center justify-center gap-1.5 pt-1 text-[13px] font-semibold text-navy-500 transition hover:text-navy-900"
            >
              <ArrowLeft className="h-3.5 w-3.5" />
              Kembali ke Login
            </button>
          </form>
        )}
        {/* Install the backoffice as its own app (PWA); hidden once installed. */}
        <div className="mt-5 flex justify-center border-t border-black/[0.06] pt-4">
          <InstallLoginItem />
        </div>
      </div>
    </div>
  );
}

function InstallLoginItem() {
  const { t } = useLocale();
  return (
    <InstallAppItem
      label={t("Pasang aplikasi PROViO Backoffice", "Install PROViO Backoffice app")}
      buttonClassName="inline-flex items-center gap-2 rounded-lg px-3 py-1.5 text-[12.5px] font-medium text-[#007aff] transition hover:bg-[#007aff]/[0.06]"
      hintClassName="mx-auto max-w-xs px-3 pb-1 text-center text-[12px] leading-relaxed text-slate-500"
    />
  );
}

export default function BackofficeLoginPage() {
  return (
    <Suspense>
      <LoginForm />
    </Suspense>
  );
}
