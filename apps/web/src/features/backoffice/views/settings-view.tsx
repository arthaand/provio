"use client";

import { useEffect, useState } from "react";
import { ShieldCheck } from "lucide-react";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/form";
import { EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { formatDateTime } from "@/lib/utils/format";
import { bo, boErrorMessage, canAccess, passwordProblem } from "../api";
import { useBackofficeAdmin } from "../shell";
import { SectionCard } from "../ui";

export function SettingsView() {
  const admin = useBackofficeAdmin();
  const canManageAccess = canAccess(admin ?? undefined, "rbac");

  // Invite-only login access control state
  const [inviteOnly, setInviteOnly] = useState<boolean>(true);
  const [accessLoading, setAccessLoading] = useState(false);
  const [accessSaving, setAccessSaving] = useState(false);
  const [accessError, setAccessError] = useState<string | null>(null);
  const [accessDone, setAccessDone] = useState<string | null>(null);

  // Change password state
  const [oldPw, setOldPw] = useState("");
  const [newPw, setNewPw] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState(false);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (!canManageAccess) return;
    setAccessLoading(true);
    bo<{ invite_only_login: boolean }>("/settings/access")
      .then((res) => setInviteOnly(res.invite_only_login))
      .catch((err) => setAccessError(boErrorMessage(err)))
      .finally(() => setAccessLoading(false));
  }, [canManageAccess]);

  async function saveAccess(next: boolean) {
    setAccessError(null);
    setAccessDone(null);
    setAccessSaving(true);
    try {
      const res = await bo<{ invite_only_login: boolean }>("/settings/access", {
        method: "PUT",
        body: { invite_only_login: next },
      });
      setInviteOnly(res.invite_only_login);
      setAccessDone(
        res.invite_only_login
          ? "Pembatasan invite-only AKTIF. Hanya akun utama dan email undangan resmi yang dapat masuk."
          : "Pembatasan invite-only NONAKTIF. Semua email Google / akun terdaftar kini dapat masuk ke PROViO.",
      );
    } catch (err) {
      setAccessError(boErrorMessage(err));
    } finally {
      setAccessSaving(false);
    }
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    setDone(false);
    if (newPw !== confirm) return setError("Password baru dan konfirmasi tidak cocok.");
    const p = passwordProblem(newPw);
    if (p) return setError(p);
    setSaving(true);
    try {
      await bo("/auth/change-password", { method: "POST", body: { old_password: oldPw, new_password: newPw } });
      setDone(true);
      setOldPw("");
      setNewPw("");
      setConfirm("");
    } catch (err) {
      setError(boErrorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="max-w-2xl space-y-4">
      <EnterprisePageHeader category="Pengaturan" title="Pengaturan Backoffice" description="Profil, kontrol akses login PROViO, dan keamanan akun backoffice Anda." />

      {canManageAccess && (
        <SectionCard
          title="Kontrol Akses Login PROViO"
          description="Aktifkan atau nonaktifkan pembatasan login khusus akun utama dan email yang telah menerima undangan resmi."
        >
          {accessError && (
            <Alert tone="error" className="mb-4">
              {accessError}
            </Alert>
          )}
          {accessDone && (
            <Alert tone="success" className="mb-4">
              {accessDone}
            </Alert>
          )}

          <div className="flex flex-col gap-4 rounded-xl border border-slate-200 bg-slate-50/70 p-4 sm:flex-row sm:items-center sm:justify-between">
            <div className="flex items-start gap-3">
              <span
                className={`mt-0.5 flex h-9 w-9 shrink-0 items-center justify-center rounded-lg ${
                  inviteOnly ? "bg-amber-100 text-amber-700" : "bg-emerald-100 text-emerald-700"
                }`}
              >
                <ShieldCheck className="h-4 w-4" />
              </span>
              <div>
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-sm font-semibold text-navy-900">
                    Mode Invite-Only Login
                  </span>
                  <span
                    className={`rounded-full px-2 py-0.5 text-[10px] font-bold uppercase tracking-wider ${
                      inviteOnly
                        ? "bg-amber-100 text-amber-800"
                        : "bg-emerald-100 text-emerald-800"
                    }`}
                  >
                    {inviteOnly ? "Aktif" : "Nonaktif"}
                  </span>
                </div>
                <p className="mt-1 text-xs leading-relaxed text-navy-500">
                  {inviteOnly
                    ? "Saat ini hanya akun utama dan email yang telah menerima undangan resmi yang dapat masuk ke PROViO."
                    : "Semua email Google atau akun terdaftar dapat masuk ke PROViO tanpa blokir invite-only."}
                </p>
              </div>
            </div>

            <button
              type="button"
              role="switch"
              aria-checked={inviteOnly}
              disabled={accessLoading || accessSaving}
              onClick={() => saveAccess(!inviteOnly)}
              className={`relative inline-flex h-7 w-12 shrink-0 items-center rounded-full transition-colors disabled:opacity-50 ${
                inviteOnly ? "bg-amber-500" : "bg-slate-300"
              }`}
            >
              <span
                className={`inline-block h-5 w-5 transform rounded-full bg-white shadow transition-transform ${
                  inviteOnly ? "translate-x-6" : "translate-x-1"
                }`}
              />
            </button>
          </div>
          <p className="mt-2.5 text-[11px] text-navy-500">
            Perubahan berlaku langsung (real-time) tanpa restart API dan dicatat pada Audit Log.
          </p>
        </SectionCard>
      )}

      {admin && (
        <SectionCard title="Profil">
          <dl className="grid grid-cols-1 gap-3 text-[13px] sm:grid-cols-2">
            <div>
              <dt className="text-[11px] font-semibold text-navy-500 uppercase">Nama</dt>
              <dd className="text-navy-900">{admin.full_name}</dd>
            </div>
            <div>
              <dt className="text-[11px] font-semibold text-navy-500 uppercase">Email</dt>
              <dd className="text-navy-900">{admin.email}</dd>
            </div>
            <div>
              <dt className="text-[11px] font-semibold text-navy-500 uppercase">Role</dt>
              <dd className="text-navy-900">{admin.role_name}</dd>
            </div>
            <div>
              <dt className="text-[11px] font-semibold text-navy-500 uppercase">Login terakhir</dt>
              <dd className="text-navy-900">{formatDateTime(admin.last_login_at)}</dd>
            </div>
          </dl>
        </SectionCard>
      )}

      <SectionCard title="Ganti Password" description="Sesi login lain di perangkat berbeda akan dikeluarkan.">
        {error && (
          <Alert tone="error" className="mb-4">
            {error}
          </Alert>
        )}
        {done && (
          <Alert tone="success" className="mb-4">
            Password berhasil diubah.
          </Alert>
        )}
        <form onSubmit={submit} className="space-y-4">
          <Field label="Password lama" htmlFor="s-old">
            <Input id="s-old" type="password" autoComplete="current-password" required value={oldPw} onChange={(e) => setOldPw(e.target.value)} />
          </Field>
          <Field label="Password baru" htmlFor="s-new" hint="Min. 8 karakter: huruf besar, huruf kecil, angka, dan karakter spesial (mis. @ ! #).">
            <Input id="s-new" type="password" autoComplete="new-password" required value={newPw} onChange={(e) => setNewPw(e.target.value)} />
          </Field>
          <Field label="Konfirmasi password baru" htmlFor="s-confirm">
            <Input id="s-confirm" type="password" autoComplete="new-password" required value={confirm} onChange={(e) => setConfirm(e.target.value)} />
          </Field>
          <Button type="submit" loading={saving}>
            Simpan password baru
          </Button>
        </form>
      </SectionCard>
    </div>
  );
}
