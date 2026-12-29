"use client";

import { useState } from "react";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/form";
import { EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { formatDateTime } from "@/lib/utils/format";
import { bo, boErrorMessage, passwordProblem } from "../api";
import { useBackofficeAdmin } from "../shell";
import { SectionCard } from "../ui";

export function SettingsView() {
  const admin = useBackofficeAdmin();
  const [oldPw, setOldPw] = useState("");
  const [newPw, setNewPw] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState(false);
  const [saving, setSaving] = useState(false);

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
    <div className="max-w-2xl">
      <EnterprisePageHeader category="Akun" title="Pengaturan Akun" description="Profil dan keamanan akun backoffice Anda." />
      {admin && (
        <SectionCard title="Profil" className="mb-4">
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
