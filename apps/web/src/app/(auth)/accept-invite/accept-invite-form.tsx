"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  Boxes,
  CheckCircle2,
  Eye,
  EyeOff,
  KeyRound,
  MailCheck,
  ShieldCheck,
  ShoppingBag,
  Sparkles,
  Store,
} from "lucide-react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useState } from "react";
import { clearTenantBrowserCache } from "@/app/providers";
import { api, errorMessage } from "@/lib/api/client";
import type { ProvioModuleCode } from "@/lib/api/types";
import {
  evaluatePasswordStrength,
  isStrongPassword,
  PASSWORD_POLICY_ERROR,
} from "@/lib/auth/password-policy";
import { sendEncryptedAuthRequest } from "@/lib/auth/payload-crypto";
import { cn } from "@/lib/utils/format";

type InvitationInspectResponse = {
  invitation_id: string;
  merchant_id: string;
  merchant_name: string;
  user_id: string;
  email: string;
  username?: string;
  has_password: boolean;
  inviter_email?: string;
  role_code: string;
  role_name: string;
  store_access_scope: "ALL_STORES" | "SELECTED_STORES";
  allowed_store_codes: string[];
  allowed_modules: ProvioModuleCode[];
  expires_at: string;
};

type AcceptInviteResponse = {
  user_id: string;
  email: string;
  seller_id: string;
  seller_name: string;
  role_code: string;
  role_name: string;
  allowed_modules: ProvioModuleCode[];
  expires_at: string;
};

const MODULE_META: Record<
  ProvioModuleCode,
  { label: string; home: string; icon: typeof Boxes; pillClass: string }
> = {
  SENTRIX: {
    label: "PROViO Inventory",
    home: "/dashboard",
    icon: Boxes,
    pillClass: "border-[#BFDBFE] bg-[#EFF6FF] text-[#1D4ED8]",
  },
  COMMERCE: {
    label: "PROViO Commerce",
    home: "/commerce",
    icon: Store,
    pillClass: "border-[#FED7AA] bg-[#FFF7ED] text-[#C2410C]",
  },
  PROCURE: {
    label: "PROViO Procure",
    home: "/purchase",
    icon: ShoppingBag,
    pillClass: "border-[#A7F3D0] bg-[#ECFDF5] text-[#047857]",
  },
  INSIGHT: {
    label: "PROViO Insight",
    home: "/insight",
    icon: Sparkles,
    pillClass: "border-[#DDD6FE] bg-[#F5F3FF] text-[#6D28D9]",
  },
  GROWTH: {
    label: "PROViO Growth",
    home: "/growth",
    icon: Sparkles,
    pillClass: "border-[#BAE6FD] bg-[#F0F9FF] text-[#0369A1]",
  },
  FINANCE: {
    label: "PROViO Finance",
    home: "/finance",
    icon: Sparkles,
    pillClass: "border-[#6EE7B7] bg-[#ECFDF5] text-[#065F46]",
  },
};

function resolveDefaultLanding(_mods?: ProvioModuleCode[]): string {
  return "/dashboard";
}

export function AcceptInviteForm() {
  const searchParams = useSearchParams();
  const router = useRouter();
  const queryClient = useQueryClient();
  const token = (searchParams.get("token") ?? "").trim();

  const inspectQuery = useQuery({
    queryKey: ["inspect-invitation", token],
    queryFn: () =>
      api<InvitationInspectResponse>(
        `/auth/invitations/inspect?token=${encodeURIComponent(token)}`,
      ),
    enabled: token.length >= 20,
    retry: false,
  });

  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [updateExistingPassword, setUpdateExistingPassword] = useState(false);
  const [showPw, setShowPw] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [submitErr, setSubmitErr] = useState<string | null>(null);

  if (!token || token.length < 20) {
    return (
      <div className="space-y-4 rounded-2xl border border-[#FECACA] bg-[#FEF2F2] p-6 text-center">
        <AlertTriangle className="mx-auto h-9 w-9 text-[#DC2626]" />
        <h1 className="text-[18px] font-bold text-[#0F172A]">Tautan Undangan Tidak Lengkap</h1>
        <p className="text-[13px] text-[#64748B]">
          Token verifikasi tidak ditemukan pada URL. Pastikan Anda membuka tautan lengkap yang dikirimkan ke email Anda.
        </p>
        <Link
          href="/login"
          className="inline-flex h-10 items-center justify-center rounded-xl bg-[#0F172A] px-5 text-[13px] font-semibold text-white hover:bg-[#1E293B]"
        >
          Ke Halaman Login
        </Link>
      </div>
    );
  }

  if (inspectQuery.isLoading) {
    return (
      <div className="space-y-3 py-10 text-center">
        <div className="mx-auto h-8 w-8 animate-spin rounded-full border-2 border-[#007AFF] border-t-transparent" />
        <p className="text-[13.5px] font-medium text-[#475569]">
          Memverifikasi tautan undangan PROViO...
        </p>
      </div>
    );
  }

  if (inspectQuery.isError || !inspectQuery.data) {
    return (
      <div className="space-y-4 rounded-2xl border border-[#FECACA] bg-[#FEF2F2] p-6 text-center">
        <AlertTriangle className="mx-auto h-9 w-9 text-[#DC2626]" />
        <h1 className="text-[18px] font-bold text-[#0F172A]">
          Tautan Undangan Tidak Valid atau Kedaluwarsa
        </h1>
        <p className="text-[13px] text-[#475569]">
          {errorMessage(inspectQuery.error) ||
            "Tautan undangan ini sudah pernah digunakan, dibatalkan, atau melewati masa berlaku 72 jam."}
        </p>
        <p className="text-[12px] text-[#64748B]">
          Minta Owner organisasi Anda mengirimkan ulang undangan baru, atau masuk jika akun Anda sudah aktif.
        </p>
        <Link
          href="/login"
          className="inline-flex h-10 items-center justify-center rounded-xl bg-[#007AFF] px-5 text-[13px] font-semibold text-white hover:bg-[#0062CC]"
        >
          Masuk ke Akun
        </Link>
      </div>
    );
  }

  const inv = inspectQuery.data;
  const mustSetPassword = !inv.has_password || updateExistingPassword;

  async function handleAccept(e: React.FormEvent) {
    e.preventDefault();
    setSubmitErr(null);

    if (mustSetPassword) {
      if (!isStrongPassword(password)) {
        setSubmitErr(PASSWORD_POLICY_ERROR);
        return;
      }
      if (password !== confirmPassword) {
        setSubmitErr("Konfirmasi kata sandi tidak sama.");
        return;
      }
    }

    setSubmitting(true);
    try {
      const res = await sendEncryptedAuthRequest<AcceptInviteResponse>(
        "/auth/invitations/accept",
        {
          token,
          username: username.trim() || (inv.username ?? ""),
          password: mustSetPassword ? password : "",
        },
        "POST",
      );
      clearTenantBrowserCache();
      queryClient.clear();
      router.replace(resolveDefaultLanding(res.allowed_modules));
      router.refresh();
    } catch (err) {
      setSubmitErr(errorMessage(err));
      setSubmitting(false);
    }
  }

  return (
    <div className="space-y-5">
      <div>
        <div className="mb-2 inline-flex items-center gap-1.5 rounded-full border border-[#BFDBFE] bg-[#EFF6FF] px-3 py-1 text-[11px] font-bold text-[#1D4ED8]">
          <MailCheck className="h-3.5 w-3.5" />
          <span>Verifikasi Undangan Email</span>
        </div>
        <h1 className="text-[22px] font-extrabold tracking-tight text-[#0F172A]">
          Terima Undangan {inv.merchant_name}
        </h1>
        <p className="mt-1 text-[13px] text-[#475569]">
          {inv.inviter_email ? (
            <>
              Diundang oleh <strong>{inv.inviter_email}</strong>.{" "}
            </>
          ) : null}
          Selesaikan verifikasi di bawah untuk mengaktifkan akses akun Anda.
        </p>
      </div>

      {/* Summary of Granted Access */}
      <div className="space-y-2.5 rounded-2xl border border-[#E2E8F0] bg-[#F8FAFC] p-4 text-[12.5px]">
        <div className="flex items-center justify-between gap-2">
          <span className="text-[#64748B]">Email Akun</span>
          <span className="font-mono font-bold text-[#0F172A]">{inv.email}</span>
        </div>
        <div className="flex items-center justify-between gap-2">
          <span className="text-[#64748B]">Role Jabatan</span>
          <span className="inline-flex items-center gap-1 font-bold text-[#1D4ED8]">
            <ShieldCheck className="h-3.5 w-3.5" />
            {inv.role_name}
          </span>
        </div>
        <div className="flex items-start justify-between gap-2">
          <span className="text-[#64748B]">Cakupan Store</span>
          <span className="text-right font-semibold text-[#0F172A]">
            {inv.store_access_scope === "SELECTED_STORES" && inv.allowed_store_codes.length > 0 ? (
              <span className="inline-flex flex-wrap justify-end gap-1">
                {inv.allowed_store_codes.map((code) => (
                  <span
                    key={code}
                    className="rounded border border-[#CBD5E1] bg-white px-1.5 py-0.5 font-mono text-[11px]"
                  >
                    {code}
                  </span>
                ))}
              </span>
            ) : (
              <span className="inline-flex items-center gap-1">
                <Store className="h-3.5 w-3.5 text-[#007AFF]" />
                Semua Store Seller
              </span>
            )}
          </span>
        </div>
        <div className="border-t border-[#E2E8F0] pt-2.5">
          <p className="mb-1.5 text-[11.5px] font-semibold text-[#64748B]">
            Hak Akses Fitur Produk PROViO:
          </p>
          <div className="flex flex-wrap gap-1.5">
            {inv.allowed_modules.map((mod) => {
              const meta = MODULE_META[mod];
              if (!meta) return null;
              const Icon = meta.icon;
              return (
                <span
                  key={mod}
                  className={cn(
                    "inline-flex items-center gap-1 rounded-lg border px-2.5 py-1 text-[11.5px] font-bold",
                    meta.pillClass,
                  )}
                >
                  <Icon className="h-3.5 w-3.5" />
                  {meta.label}
                </span>
              );
            })}
          </div>
        </div>
      </div>

      {submitErr && (
        <div className="rounded-xl border border-[#FECACA] bg-[#FEF2F2] px-3.5 py-2.5 text-[12.5px] font-medium text-[#991B1B]">
          {submitErr}
        </div>
      )}

      <form onSubmit={handleAccept} className="space-y-4">
        {!inv.username && (
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">
              Username (Opsional · untuk login cepat selain email)
            </label>
            <input
              type="text"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              placeholder="contoh: staf.gudang01"
              pattern="[a-zA-Z0-9._-]{3,40}"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] text-[#0F172A] focus:border-[#007AFF] focus:outline-none"
            />
          </div>
        )}

        {inv.has_password && (
          <label className="flex cursor-pointer items-center gap-2 rounded-xl border border-[#E2E8F0] bg-white px-3.5 py-2.5 text-[12.5px] text-[#334155]">
            <input
              type="checkbox"
              checked={updateExistingPassword}
              onChange={(e) => setUpdateExistingPassword(e.target.checked)}
              className="h-4 w-4 rounded border-[#CBD5E1] text-[#007AFF]"
            />
            <span>Perbarui kata sandi akun saya sekaligus saat menerima undangan ini</span>
          </label>
        )}

        {mustSetPassword && (
          <>
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">
                Buat Kata Sandi Akun * (Minimal 12 Karakter)
              </label>
              <div className="relative">
                <input
                  type={showPw ? "text" : "password"}
                  required
                  minLength={12}
                  autoComplete="new-password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="Minimal 12 karakter"
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white pr-10 pl-3 text-[13px] text-[#0F172A] focus:border-[#007AFF] focus:outline-none"
                />
                <button
                  type="button"
                  onClick={() => setShowPw((v) => !v)}
                  aria-label={showPw ? "Sembunyikan sandi" : "Lihat sandi"}
                  className="absolute top-1/2 right-2.5 -translate-y-1/2 rounded p-1 text-[#64748B] hover:text-[#0F172A]"
                >
                  {showPw ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                </button>
              </div>
              <ul className="mt-2 grid grid-cols-1 gap-1 text-[11.5px] sm:grid-cols-2">
                {evaluatePasswordStrength(password).rules.map((r) => (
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
            </div>

            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">
                Konfirmasi Kata Sandi *
              </label>
              <input
                type={showPw ? "text" : "password"}
                required
                minLength={12}
                autoComplete="new-password"
                value={confirmPassword}
                onChange={(e) => setConfirmPassword(e.target.value)}
                placeholder="Ketik ulang kata sandi"
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] text-[#0F172A] focus:border-[#007AFF] focus:outline-none"
              />
            </div>
          </>
        )}

        <button
          type="submit"
          disabled={submitting}
          className="inline-flex h-11 w-full items-center justify-center gap-2 rounded-xl bg-[#007AFF] text-[13.5px] font-bold text-white shadow-sm transition hover:bg-[#0062CC] disabled:opacity-60"
        >
          {mustSetPassword ? (
            <KeyRound className="h-4 w-4" />
          ) : (
            <CheckCircle2 className="h-4 w-4" />
          )}
          <span>
            {submitting
              ? "Memverifikasi & Mengaktifkan Akun..."
              : "Verifikasi Email & Masuk ke PROViO"}
          </span>
        </button>
      </form>
    </div>
  );
}
