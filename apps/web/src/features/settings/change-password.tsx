"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Eye, EyeOff, KeyRound, Lock, ShieldCheck } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Field, Input } from "@/components/ui/form";
import { ApiError, errorMessage } from "@/lib/api/client";
import {
  evaluatePasswordStrength,
  isStrongPassword,
  PASSWORD_POLICY_ERROR,
} from "@/lib/auth/password-policy";
import { sendEncryptedAuthRequest } from "@/lib/auth/payload-crypto";
import { useSession } from "@/lib/auth/session";

type PasswordFormValues = {
  current_password: string;
  new_password: string;
  confirm: string;
};

function buildPasswordSchema(requiresCurrentPassword: boolean) {
  return z
    .object({
      current_password: requiresCurrentPassword
        ? z.string().min(1, "Password saat ini wajib diisi")
        : z.string(),
      new_password: z
        .string()
        .min(12, "Password baru minimal 12 karakter")
        .refine(isStrongPassword, PASSWORD_POLICY_ERROR),
      confirm: z.string().min(1, "Konfirmasi password baru wajib diisi"),
    })
    .refine((v) => v.new_password === v.confirm, {
      message: "Konfirmasi password tidak sama",
      path: ["confirm"],
    })
    .refine((v) => !requiresCurrentPassword || v.current_password !== v.new_password, {
      message: "Password baru harus berbeda dari password saat ini",
      path: ["new_password"],
    });
}

function PasswordInputWithToggle({
  id,
  autoComplete,
  placeholder,
  invalid,
  registration,
}: {
  id: string;
  autoComplete: string;
  placeholder?: string;
  invalid?: boolean;
  registration: ReturnType<ReturnType<typeof useForm<PasswordFormValues>>["register"]>;
}) {
  const [visible, setVisible] = useState(false);
  return (
    <div className="relative">
      <Input
        id={id}
        type={visible ? "text" : "password"}
        autoComplete={autoComplete}
        placeholder={placeholder}
        aria-invalid={invalid}
        className="pr-10"
        {...registration}
      />
      <button
        type="button"
        onClick={() => setVisible((prev) => !prev)}
        aria-label={visible ? "Sembunyikan password" : "Tampilkan password"}
        className="absolute top-1/2 right-2 flex h-7 w-7 -translate-y-1/2 items-center justify-center rounded-md text-[#64748B] transition hover:bg-[#F1F5F9] hover:text-[#0F172A]"
      >
        {visible ? <Eye className="h-4 w-4" /> : <EyeOff className="h-4 w-4" />}
      </button>
    </div>
  );
}

export function ChangePasswordCard() {
  const me = useSession();
  const queryClient = useQueryClient();
  const hasPassword = me.has_password !== false;
  const schema = useMemo(() => buildPasswordSchema(hasPassword), [hasPassword]);

  const [successMsg, setSuccessMsg] = useState<string | null>(null);

  const form = useForm<PasswordFormValues>({
    resolver: zodResolver(schema),
    defaultValues: { current_password: "", new_password: "", confirm: "" },
  });

  const isDirty = form.formState.isDirty;
  const newPasswordVal = form.watch("new_password") ?? "";

  useEffect(() => {
    if (!isDirty) return;
    const onBeforeUnload = (ev: BeforeUnloadEvent) => {
      ev.preventDefault();
      ev.returnValue = "";
    };
    window.addEventListener("beforeunload", onBeforeUnload);
    return () => window.removeEventListener("beforeunload", onBeforeUnload);
  }, [isDirty]);

  const change = useMutation({
    mutationFn: async (v: PasswordFormValues) => {
      setSuccessMsg(null);
      await sendEncryptedAuthRequest("/auth/change-password", {
        current_password: hasPassword ? v.current_password : "",
        new_password: v.new_password,
      });
    },
    onSuccess: async () => {
      const wasFirstTime = !hasPassword;
      form.reset({ current_password: "", new_password: "", confirm: "" });
      await queryClient.invalidateQueries({ queryKey: ["me"] });
      setSuccessMsg(
        wasFirstTime
          ? "Password berhasil dibuat dan dienkripsi. Sekarang Anda dapat login menggunakan email & password maupun Google."
          : "Password berhasil diperbarui dengan enkripsi end-to-end. Sesi aktif di perangkat lain telah dikeluarkan.",
      );
    },
  });

  const e = form.formState.errors;
  const serverError =
    change.error instanceof ApiError && change.error.code === "wrong_password"
      ? "Password saat ini salah. Pastikan password lama sesuai."
      : change.error instanceof ApiError && change.error.code === "weak_password"
        ? "Password baru minimal 12 karakter."
        : change.error
          ? errorMessage(change.error)
          : null;

  return (
    <Card className="rounded-2xl border-[#E6ECF5] shadow-xs">
      <CardHeader>
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            <KeyRound className="h-4 w-4 text-[#007AFF]" />
            <CardTitle>{hasPassword ? "Ubah Password" : "Buat Password Akun"}</CardTitle>
            <span className="inline-flex items-center gap-1 rounded-full bg-[#ECFDF5] px-2 py-0.5 text-[10.5px] font-bold text-[#047857]">
              <Lock className="h-3 w-3" /> ECDH P-256 + AES-256-GCM
            </span>
            {isDirty && (
              <span className="rounded-full border border-[#FDE68A] bg-[#FFFBEB] px-2 py-0.5 text-[10.5px] font-bold text-[#B45309]">
                Belum disimpan
              </span>
            )}
          </div>
          <CardDescription>
            {hasPassword
              ? "Payload kata sandi dienkripsi di browser sebelum dikirim. Setelah diubah, sesi di perangkat lain otomatis keluar."
              : `Akun ${me.email ?? "Anda"} masuk melalui Google dan belum memiliki password lokal. Buat password baru agar dapat login dengan email & password.`}
          </CardDescription>
        </div>
      </CardHeader>
      <CardContent>
        {!hasPassword && (
          <div className="mb-3.5 flex items-start gap-2 rounded-xl border border-[#DBEAFE] bg-[#F5F9FF] px-3.5 py-2.5 text-[12px] text-[#1E40AF]">
            <ShieldCheck className="mt-0.5 h-4 w-4 shrink-0 text-[#007AFF]" />
            <span>
              Anda belum pernah mengatur kata sandi lokal sebelumnya, sehingga kolom <b>Password saat ini</b> tidak diperlukan untuk pengaturan pertama kali.
            </span>
          </div>
        )}

        <form
          noValidate
          className="space-y-3.5"
          onSubmit={form.handleSubmit((v) => change.mutate(v))}
        >
          {hasPassword && (
            <Field label="Password saat ini" htmlFor="pw-current" error={e.current_password?.message}>
              <PasswordInputWithToggle
                id="pw-current"
                autoComplete="current-password"
                placeholder="Masukkan password saat ini"
                invalid={!!e.current_password}
                registration={form.register("current_password")}
              />
            </Field>
          )}

          <Field
            label="Password baru"
            htmlFor="pw-new"
            error={e.new_password?.message}
          >
            <PasswordInputWithToggle
              id="pw-new"
              autoComplete="new-password"
              placeholder="Minimal 12 karakter"
              invalid={!!e.new_password}
              registration={form.register("new_password")}
            />
            <ul className="mt-2 grid grid-cols-1 gap-1 text-[11.5px] sm:grid-cols-2">
              {evaluatePasswordStrength(newPasswordVal).rules.map((r) => (
                <li
                  key={r.key}
                  className={
                    r.pass
                      ? "flex items-center gap-1.5 font-medium text-emerald-700"
                      : "flex items-center gap-1.5 text-[#64748B]"
                  }
                >
                  <span>{r.pass ? "✓" : "○"}</span>
                  <span>{r.label}</span>
                </li>
              ))}
            </ul>
          </Field>

          <Field label="Ulangi password baru" htmlFor="pw-confirm" error={e.confirm?.message}>
            <PasswordInputWithToggle
              id="pw-confirm"
              autoComplete="new-password"
              placeholder="Ketik ulang password baru"
              invalid={!!e.confirm}
              registration={form.register("confirm")}
            />
          </Field>

          {serverError && <Alert tone="error">{serverError}</Alert>}
          {successMsg && <Alert tone="success">{successMsg}</Alert>}

          <div className="pt-1">
            <Button type="submit" loading={change.isPending}>
              {hasPassword ? "Simpan Password Baru" : "Buat Password"}
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  );
}
