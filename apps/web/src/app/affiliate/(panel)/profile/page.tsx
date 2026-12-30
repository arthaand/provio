"use client";

import { FormEvent, useEffect, useState } from "react";
import { Check, Eye, EyeOff, Lock, ShieldCheck, User } from "lucide-react";
import {
  aff,
  affErrorMessage,
  type AffiliatePartner,
} from "@/features/affiliate/api";
import {
  evaluatePasswordStrength,
  PASSWORD_POLICY_ERROR,
} from "@/lib/auth/password-policy";

type ProfileTab = "profile" | "password";

export default function AffiliateProfilePage() {
  const [tab, setTab] = useState<ProfileTab>("profile");

  // Profile & bank state
  const [fullName, setFullName] = useState("");
  const [phone, setPhone] = useState("");
  const [email, setEmail] = useState("");
  const [referralCode, setReferralCode] = useState("");
  const [bankName, setBankName] = useState("");
  const [bankNo, setBankNo] = useState("");
  const [bankHolder, setBankHolder] = useState("");
  const [origBank, setOrigBank] = useState({ name: "", no: "", holder: "" });
  const [bankPassword, setBankPassword] = useState("");
  const [showBankPw, setShowBankPw] = useState(false);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");

  // Change password state
  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [showCurrent, setShowCurrent] = useState(false);
  const [showNew, setShowNew] = useState(false);
  const [pwSaving, setPwSaving] = useState(false);
  const [pwError, setPwError] = useState("");
  const [pwSuccess, setPwSuccess] = useState("");

  const strength = evaluatePasswordStrength(newPassword);

  useEffect(() => {
    aff<{ partner: AffiliatePartner }>("/me")
      .then((res) => {
        const p = res.partner;
        setFullName(p.full_name);
        setPhone(p.phone);
        setEmail(p.email);
        setReferralCode(p.referral_code);
        setBankName(p.bank_name);
        setBankNo(p.bank_account_no);
        setBankHolder(p.bank_account_holder);
        setOrigBank({
          name: p.bank_name,
          no: p.bank_account_no,
          holder: p.bank_account_holder,
        });
      })
      .catch((err) => setError(affErrorMessage(err)))
      .finally(() => setLoading(false));
  }, []);

  const bankChanged =
    bankName.trim() !== origBank.name ||
    bankNo.trim() !== origBank.no ||
    bankHolder.trim() !== origBank.holder;

  async function onSave(e: FormEvent) {
    e.preventDefault();
    setError("");
    setSuccess("");
    if (bankChanged && !bankPassword) {
      setError(
        "Masukkan password saat ini untuk menyimpan perubahan rekening bank.",
      );
      return;
    }
    setSaving(true);
    try {
      const res = await aff<{ partner: AffiliatePartner }>("/profile", {
        method: "PUT",
        body: {
          full_name: fullName,
          phone,
          bank_name: bankName,
          bank_account_no: bankNo,
          bank_account_holder: bankHolder,
          current_password: bankChanged ? bankPassword : "",
        },
      });
      const updated = res.partner;
      setOrigBank({
        name: updated.bank_name,
        no: updated.bank_account_no,
        holder: updated.bank_account_holder,
      });
      setBankPassword("");
      setSuccess("Profil dan data rekening bank berhasil disimpan.");
    } catch (err) {
      setError(affErrorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  async function onChangePassword(e: FormEvent) {
    e.preventDefault();
    setPwError("");
    setPwSuccess("");
    if (!strength.allPassed) {
      setPwError(PASSWORD_POLICY_ERROR);
      return;
    }
    if (newPassword !== confirmPassword) {
      setPwError("Konfirmasi password baru tidak cocok.");
      return;
    }
    setPwSaving(true);
    try {
      await aff("/password", {
        method: "PUT",
        body: {
          current_password: currentPassword,
          new_password: newPassword,
        },
      });
      setPwSuccess("Password akun affiliate berhasil diperbarui.");
      setCurrentPassword("");
      setNewPassword("");
      setConfirmPassword("");
    } catch (err) {
      setPwError(affErrorMessage(err));
    } finally {
      setPwSaving(false);
    }
  }

  if (loading) {
    return <div className="text-sm text-slate-500">Memuat profil...</div>;
  }

  return (
    <div className="max-w-2xl space-y-5">
      <div>
        <h1 className="text-2xl font-bold text-slate-900">Pengaturan Akun</h1>
        <p className="mt-1 text-sm text-slate-500">
          Kelola informasi profil, rekening pencairan komisi, dan keamanan
          password akun Anda.
        </p>
      </div>

      {/* Tabs */}
      <div className="grid w-full grid-cols-2 rounded-xl border border-slate-200 bg-slate-100 p-1 sm:inline-grid sm:w-auto">
        <button
          type="button"
          onClick={() => setTab("profile")}
          className={`inline-flex items-center justify-center gap-2 rounded-lg px-3 py-2 text-sm font-medium whitespace-nowrap transition sm:px-4 ${
            tab === "profile"
              ? "bg-white text-brand-600 shadow-sm ring-1 ring-slate-200/70"
              : "text-slate-600 hover:text-slate-900"
          }`}
        >
          <User className="h-4 w-4 shrink-0" />
          <span className="sm:hidden">Profil & Bank</span>
          <span className="hidden sm:inline">Profil & Rekening Bank</span>
        </button>
        <button
          type="button"
          onClick={() => setTab("password")}
          className={`inline-flex items-center justify-center gap-2 rounded-lg px-3 py-2 text-sm font-medium whitespace-nowrap transition sm:px-4 ${
            tab === "password"
              ? "bg-white text-brand-600 shadow-sm ring-1 ring-slate-200/70"
              : "text-slate-600 hover:text-slate-900"
          }`}
        >
          <Lock className="h-4 w-4 shrink-0" />
          Ganti Password
        </button>
      </div>

      {tab === "profile" ? (
        <form
          onSubmit={onSave}
          className="space-y-4 rounded-xl border border-slate-200 bg-white p-6 shadow-sm"
        >
          {error && (
            <div className="rounded-lg border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-sm text-rose-700">
              {error}
            </div>
          )}
          {success && (
            <div className="rounded-lg border border-emerald-200 bg-emerald-50 px-3.5 py-2.5 text-sm text-emerald-700">
              {success}
            </div>
          )}

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-500">
                Email
              </label>
              <input
                disabled
                value={email}
                className="w-full rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 text-sm text-slate-500"
              />
            </div>
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-500">
                Kode Referral
              </label>
              <input
                disabled
                value={referralCode}
                className="w-full rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-sm font-semibold text-brand-600"
              />
            </div>
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-700">
                Nama Lengkap
              </label>
              <input
                required
                value={fullName}
                onChange={(e) => setFullName(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-100"
              />
            </div>
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-700">
                No. WhatsApp / HP
              </label>
              <input
                value={phone}
                onChange={(e) => setPhone(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-100"
              />
            </div>
          </div>

          <div className="border-t border-slate-100 pt-4">
            <h2 className="mb-3 text-sm font-semibold text-slate-900">
              Rekening Pencairan Komisi
            </h2>
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <div>
                <label className="mb-1 block text-xs font-medium text-slate-700">
                  Nama Bank
                </label>
                <input
                  placeholder="BCA / Mandiri / BNI / BRI"
                  value={bankName}
                  onChange={(e) => setBankName(e.target.value)}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-100"
                />
              </div>
              <div>
                <label className="mb-1 block text-xs font-medium text-slate-700">
                  No. Rekening
                </label>
                <input
                  placeholder="1234567890"
                  value={bankNo}
                  onChange={(e) => setBankNo(e.target.value)}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-sm outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-100"
                />
              </div>
            </div>
            <div className="mt-4">
              <label className="mb-1 block text-xs font-medium text-slate-700">
                Nama Pemilik Rekening
              </label>
              <input
                placeholder="Sesuai buku tabungan"
                value={bankHolder}
                onChange={(e) => setBankHolder(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-100"
              />
            </div>

            {bankChanged && (
              <div className="mt-4 rounded-xl border border-amber-200 bg-amber-50 p-3.5">
                <div className="mb-2 flex items-center gap-2 text-xs font-semibold text-amber-800">
                  <ShieldCheck className="h-4 w-4 shrink-0 text-amber-600" />
                  Verifikasi Password Diperlukan untuk Mengubah Rekening
                </div>
                <div className="relative">
                  <input
                    type={showBankPw ? "text" : "password"}
                    required
                    value={bankPassword}
                    onChange={(e) => setBankPassword(e.target.value)}
                    placeholder="Masukkan password akun affiliate saat ini"
                    className="w-full rounded-lg border border-amber-300 bg-white px-3 py-2 pr-10 text-sm outline-none focus:border-amber-500 focus:ring-2 focus:ring-amber-100"
                  />
                  <button
                    type="button"
                    onClick={() => setShowBankPw((v) => !v)}
                    className="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-600"
                    aria-label="Toggle password verifikasi rekening"
                  >
                    {showBankPw ? (
                      <EyeOff className="h-4 w-4" />
                    ) : (
                      <Eye className="h-4 w-4" />
                    )}
                  </button>
                </div>
              </div>
            )}
          </div>

          <div className="pt-2">
            <button
              type="submit"
              disabled={saving}
              className="rounded-lg bg-brand-500 px-5 py-2.5 text-sm font-semibold text-white shadow-sm transition hover:bg-brand-600 disabled:opacity-60"
            >
              {saving ? "Menyimpan..." : "Simpan Perubahan"}
            </button>
          </div>
        </form>
      ) : (
        <form
          onSubmit={onChangePassword}
          className="space-y-4 rounded-xl border border-slate-200 bg-white p-6 shadow-sm"
        >
          <div>
            <h2 className="text-sm font-semibold text-slate-900">
              Keamanan & Ganti Password
            </h2>
            <p className="mt-0.5 text-xs text-slate-500">
              Gunakan kata sandi kuat untuk menjaga keamanan akun partner Anda.
            </p>
          </div>

          {pwError && (
            <div className="rounded-lg border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-sm text-rose-700">
              {pwError}
            </div>
          )}
          {pwSuccess && (
            <div className="rounded-lg border border-emerald-200 bg-emerald-50 px-3.5 py-2.5 text-sm text-emerald-700">
              {pwSuccess}
            </div>
          )}

          <div>
            <label className="mb-1 block text-xs font-medium text-slate-700">
              Password Saat Ini
            </label>
            <div className="relative">
              <input
                type={showCurrent ? "text" : "password"}
                required
                value={currentPassword}
                onChange={(e) => setCurrentPassword(e.target.value)}
                placeholder="Masukkan password saat ini"
                className="w-full rounded-lg border border-slate-300 px-3 py-2 pr-10 text-sm outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-100"
              />
              <button
                type="button"
                onClick={() => setShowCurrent((v) => !v)}
                className="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-600"
                aria-label="Toggle password saat ini"
              >
                {showCurrent ? (
                  <EyeOff className="h-4 w-4" />
                ) : (
                  <Eye className="h-4 w-4" />
                )}
              </button>
            </div>
          </div>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-700">
                Password Baru
              </label>
              <div className="relative">
                <input
                  type={showNew ? "text" : "password"}
                  required
                  value={newPassword}
                  onChange={(e) => setNewPassword(e.target.value)}
                  placeholder="Minimal 12 karakter"
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 pr-10 text-sm outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-100"
                />
                <button
                  type="button"
                  onClick={() => setShowNew((v) => !v)}
                  className="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-600"
                  aria-label="Toggle password baru"
                >
                  {showNew ? (
                    <EyeOff className="h-4 w-4" />
                  ) : (
                    <Eye className="h-4 w-4" />
                  )}
                </button>
              </div>
            </div>
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-700">
                Konfirmasi Password Baru
              </label>
              <input
                type={showNew ? "text" : "password"}
                required
                value={confirmPassword}
                onChange={(e) => setConfirmPassword(e.target.value)}
                placeholder="Ulangi password baru"
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-100"
              />
            </div>
          </div>

          {newPassword.length > 0 && (
            <div className="rounded-lg border border-slate-200 bg-slate-50 p-3">
              <div className="mb-2 h-1.5 w-full overflow-hidden rounded-full bg-slate-200">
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
                      r.pass ? "font-medium text-emerald-700" : "text-slate-500"
                    }`}
                  >
                    <Check
                      className={`h-3 w-3 ${r.pass ? "text-emerald-600" : "text-slate-300"}`}
                    />
                    {r.label}
                  </div>
                ))}
              </div>
            </div>
          )}

          <div className="pt-1">
            <button
              type="submit"
              disabled={pwSaving}
              className="rounded-lg bg-slate-900 px-5 py-2.5 text-sm font-semibold text-white shadow-sm transition hover:bg-slate-800 disabled:opacity-60"
            >
              {pwSaving ? "Memperbarui..." : "Perbarui Password"}
            </button>
          </div>
        </form>
      )}
    </div>
  );
}
