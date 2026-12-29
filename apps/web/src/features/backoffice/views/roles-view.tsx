"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { KeyRound, Lock, Pencil, Plus, Trash2 } from "lucide-react";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Field, Input, Select, Textarea } from "@/components/ui/form";
import { ConfirmDialog, EnterpriseDataTable, EnterprisePageHeader, type TableColumn } from "@/components/enterprise/enterprise-ui";
import { cn, formatDateTime } from "@/lib/utils/format";
import { bo, passwordProblem, type Admin, type AuditEntry, type MeResponse, type Role } from "../api";
import { useBackofficeAdmin } from "../shell";
import { BoStatus, Checkbox, Modal, SectionCard, useBoList, useToast } from "../ui";

type Tab = "admins" | "roles" | "audit";

export function RolesView() {
  const [tab, setTab] = useState<Tab>("admins");
  return (
    <div>
      <EnterprisePageHeader category="Sistem" title="Admin & Role" description="Kelola akun administrator backoffice, hak akses menu per role, dan jejak audit." />
      <div className="mb-4 inline-flex rounded-xl bg-black/[0.05] p-1" role="tablist">
        {(
          [
            ["admins", "Akun Admin"],
            ["roles", "Role & Akses Menu"],
            ["audit", "Audit Log"],
          ] as const
        ).map(([k, label]) => (
          <button
            key={k}
            role="tab"
            aria-selected={tab === k}
            onClick={() => setTab(k)}
            className={cn("rounded-lg px-3.5 py-1.5 text-[13px] font-medium transition", tab === k ? "bg-white text-navy-900 shadow-sm" : "text-navy-500 hover:text-navy-900")}
          >
            {label}
          </button>
        ))}
      </div>
      {tab === "admins" && <AdminsTab />}
      {tab === "roles" && <RolesTab />}
      {tab === "audit" && <AuditTab />}
    </div>
  );
}

/* ------------------------------------------------------------ admins */

type AdminForm = { email: string; full_name: string; password: string; role_id: string; status: "ACTIVE" | "DISABLED" };

function AdminsTab() {
  const qc = useQueryClient();
  const toast = useToast();
  const me = useBackofficeAdmin();
  const admins = useBoList<Admin>(["admins"], "/admins");
  const roles = useBoList<Role>(["roles"], "/roles");
  const [editing, setEditing] = useState<Admin | "new" | null>(null);
  const [form, setForm] = useState<AdminForm>({ email: "", full_name: "", password: "", role_id: "", status: "ACTIVE" });
  const [resetFor, setResetFor] = useState<Admin | null>(null);
  const [newPw, setNewPw] = useState("");
  const [deleting, setDeleting] = useState<Admin | null>(null);
  const [saving, setSaving] = useState(false);

  function open(a: Admin | "new") {
    setEditing(a);
    setForm(
      a === "new"
        ? { email: "", full_name: "", password: "", role_id: roles.data?.find((r) => !r.is_system)?.id ?? roles.data?.[0]?.id ?? "", status: "ACTIVE" }
        : { email: a.email, full_name: a.full_name, password: "", role_id: a.role_id, status: a.status },
    );
  }

  const refresh = () => qc.invalidateQueries({ queryKey: ["backoffice"] });

  async function save(e: React.FormEvent) {
    e.preventDefault();
    if (editing === "new") {
      const p = passwordProblem(form.password);
      if (p) return toast.error(p);
    }
    setSaving(true);
    try {
      if (editing === "new") await bo("/admins", { method: "POST", body: { email: form.email, full_name: form.full_name, password: form.password, role_id: form.role_id } });
      else if (editing) await bo(`/admins/${editing.id}`, { method: "PUT", body: { full_name: form.full_name, role_id: form.role_id, status: form.status } });
      toast.success(editing === "new" ? `Admin ${form.email} dibuat.` : "Admin diperbarui.");
      setEditing(null);
      refresh();
    } catch (err) {
      toast.error(err);
    } finally {
      setSaving(false);
    }
  }

  async function resetPassword(e: React.FormEvent) {
    e.preventDefault();
    if (!resetFor) return;
    const p = passwordProblem(newPw);
    if (p) return toast.error(p);
    setSaving(true);
    try {
      await bo(`/admins/${resetFor.id}/reset-password`, { method: "POST", body: { password: newPw } });
      toast.success(`Password ${resetFor.email} direset. Sesi lamanya dicabut.`);
      setResetFor(null);
      setNewPw("");
    } catch (err) {
      toast.error(err);
    } finally {
      setSaving(false);
    }
  }

  async function remove(a: Admin) {
    try {
      await bo(`/admins/${a.id}`, { method: "DELETE" });
      toast.success(`Admin ${a.email} dihapus.`);
      refresh();
    } catch (err) {
      toast.error(err);
    } finally {
      setDeleting(null);
    }
  }

  const columns: TableColumn<Admin>[] = [
    {
      key: "admin",
      header: "Administrator",
      sortValue: (a) => a.full_name.toLowerCase(),
      csvValue: (a) => `${a.full_name} <${a.email}>`,
      render: (a) => (
        <div className="flex items-center gap-2.5">
          <span className="flex h-8 w-8 items-center justify-center rounded-full bg-gradient-to-br from-[#5856d6] to-[#007aff] text-[12px] font-semibold text-white">
            {a.full_name.slice(0, 1).toUpperCase()}
          </span>
          <div>
            <p className="font-semibold text-navy-900">
              {a.full_name} {a.id === me?.id && <span className="ml-1 rounded bg-surface px-1.5 py-0.5 text-[10px] font-medium text-navy-500">Anda</span>}
            </p>
            <p className="text-[11.5px] text-navy-500">{a.email}</p>
          </div>
        </div>
      ),
    },
    { key: "role", header: "Role", sortValue: (a) => a.role_name, render: (a) => <span className="font-medium">{a.role_name}</span> },
    {
      key: "menus",
      header: "Akses menu",
      csvValue: (a) => (a.role_code === "SUPER_ADMIN" ? "ALL" : a.menus.join(" ")),
      render: (a) => <span className="text-[12px] text-navy-500">{a.role_code === "SUPER_ADMIN" ? "Semua menu" : `${a.menus.length} menu`}</span>,
    },
    { key: "status", header: "Status", sortValue: (a) => a.status, csvValue: (a) => a.status, render: (a) => <BoStatus status={a.status} /> },
    { key: "login", header: "Login terakhir", sortValue: (a) => a.last_login_at ?? "", csvValue: (a) => a.last_login_at ?? "", render: (a) => <span className="text-[12px]">{formatDateTime(a.last_login_at)}</span> },
    {
      key: "actions",
      header: "Aksi",
      align: "right",
      render: (a) => (
        <div className="flex justify-end gap-1.5" onClick={(e) => e.stopPropagation()}>
          <Button size="sm" variant="outline" onClick={() => open(a)} aria-label={`Edit ${a.email}`}>
            <Pencil className="h-3.5 w-3.5" />
          </Button>
          <Button size="sm" variant="outline" onClick={() => setResetFor(a)} aria-label={`Reset password ${a.email}`}>
            <KeyRound className="h-3.5 w-3.5" />
          </Button>
          {a.id !== me?.id && (
            <Button size="sm" variant="outline" className="text-red-600" onClick={() => setDeleting(a)} aria-label={`Hapus ${a.email}`}>
              <Trash2 className="h-3.5 w-3.5" />
            </Button>
          )}
        </div>
      ),
    },
  ];

  const isSelf = editing !== "new" && editing?.id === me?.id;

  return (
    <>
      <EnterpriseDataTable
        data={admins.data ?? []}
        columns={columns}
        getRowId={(a) => a.id}
        isLoading={admins.isLoading}
        error={admins.error}
        onRetry={() => admins.refetch()}
        onRowClick={open}
        searchPlaceholder="Cari nama atau email admin…"
        searchMatcher={(a, q) => `${a.full_name} ${a.email}`.toLowerCase().includes(q.toLowerCase())}
        filters={[
          { key: "role", label: "Role", options: (roles.data ?? []).map((r) => ({ value: r.id, label: r.name })) },
          { key: "status", label: "Status", options: [{ value: "ACTIVE", label: "Aktif" }, { value: "DISABLED", label: "Nonaktif" }] },
        ]}
        filterMatcher={(a, f) => (!f.role || a.role_id === f.role) && (!f.status || a.status === f.status)}
        exportFilename="provio-admin.csv"
        toolbarRight={
          <Button size="sm" onClick={() => open("new")}>
            <Plus className="h-4 w-4" /> Tambah Admin
          </Button>
        }
      />

      <Modal
        open={editing !== null}
        onClose={() => setEditing(null)}
        title={editing === "new" ? "Tambah Akun Administrator" : "Edit Administrator"}
        description={isSelf ? "Role dan status akun Anda sendiri tidak dapat diubah." : undefined}
        footer={
          <>
            <Button variant="outline" onClick={() => setEditing(null)}>
              Batal
            </Button>
            <Button type="submit" form="admin-form" loading={saving}>
              Simpan
            </Button>
          </>
        }
      >
        <form id="admin-form" onSubmit={save} className="space-y-4">
          <Field label="Nama lengkap" htmlFor="ad-name">
            <Input id="ad-name" required value={form.full_name} onChange={(e) => setForm({ ...form, full_name: e.target.value })} />
          </Field>
          <Field label="Email" htmlFor="ad-email">
            <Input id="ad-email" type="email" required disabled={editing !== "new"} value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} />
          </Field>
          {editing === "new" && (
            <Field label="Password awal" htmlFor="ad-pw" hint="Min. 8 karakter: huruf besar, huruf kecil, angka, karakter spesial" error={form.password ? (passwordProblem(form.password) ?? undefined) : undefined}>
              <Input id="ad-pw" type="password" autoComplete="new-password" required value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} />
            </Field>
          )}
          <div className="grid grid-cols-2 gap-3">
            <Field label="Role" htmlFor="ad-role">
              <Select id="ad-role" value={form.role_id} disabled={isSelf} onChange={(e) => setForm({ ...form, role_id: e.target.value })}>
                {(roles.data ?? []).map((r) => (
                  <option key={r.id} value={r.id}>
                    {r.name}
                  </option>
                ))}
              </Select>
            </Field>
            {editing !== "new" && (
              <Field label="Status" htmlFor="ad-status">
                <Select id="ad-status" value={form.status} disabled={isSelf} onChange={(e) => setForm({ ...form, status: e.target.value as AdminForm["status"] })}>
                  <option value="ACTIVE">Aktif</option>
                  <option value="DISABLED">Nonaktif</option>
                </Select>
              </Field>
            )}
          </div>
        </form>
      </Modal>

      <Modal
        open={!!resetFor}
        onClose={() => setResetFor(null)}
        title={`Reset password · ${resetFor?.email ?? ""}`}
        description="Semua sesi login admin ini akan dicabut."
        footer={
          <>
            <Button variant="outline" onClick={() => setResetFor(null)}>
              Batal
            </Button>
            <Button type="submit" form="reset-form" loading={saving}>
              Reset password
            </Button>
          </>
        }
      >
        <form id="reset-form" onSubmit={resetPassword}>
          <Field label="Password baru" htmlFor="rp-pw" hint="Min. 8 karakter: huruf besar, huruf kecil, angka, karakter spesial" error={newPw ? (passwordProblem(newPw) ?? undefined) : undefined}>
            <Input id="rp-pw" type="password" autoComplete="new-password" required value={newPw} onChange={(e) => setNewPw(e.target.value)} />
          </Field>
        </form>
      </Modal>

      <ConfirmDialog
        open={!!deleting}
        onClose={() => setDeleting(null)}
        onConfirm={() => deleting && remove(deleting)}
        title="Hapus admin?"
        description={deleting ? `${deleting.email} tidak akan bisa login ke backoffice lagi.` : ""}
        confirmLabel="Hapus"
        tone="danger"
      />
    </>
  );
}

/* ------------------------------------------------------------ roles */

type RoleForm = { code: string; name: string; description: string; menus: string[] };

function RolesTab() {
  const qc = useQueryClient();
  const toast = useToast();
  const roles = useBoList<Role>(["roles"], "/roles");
  const me = useQuery({ queryKey: ["backoffice", "me"], queryFn: () => bo<MeResponse>("/auth/me") });
  const menus = me.data?.menus ?? [];
  const [editing, setEditing] = useState<Role | "new" | null>(null);
  const [form, setForm] = useState<RoleForm>({ code: "", name: "", description: "", menus: [] });
  const [saving, setSaving] = useState(false);
  const [deleting, setDeleting] = useState<Role | null>(null);

  function open(r: Role | "new") {
    setEditing(r);
    setForm(r === "new" ? { code: "", name: "", description: "", menus: [] } : { code: r.code, name: r.name, description: r.description, menus: r.menus });
  }

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setSaving(true);
    try {
      if (editing === "new") await bo("/roles", { method: "POST", body: form });
      else if (editing) await bo(`/roles/${editing.id}`, { method: "PUT", body: form });
      toast.success("Role disimpan.");
      setEditing(null);
      qc.invalidateQueries({ queryKey: ["backoffice"] });
    } catch (err) {
      toast.error(err);
    } finally {
      setSaving(false);
    }
  }

  async function remove(r: Role) {
    try {
      await bo(`/roles/${r.id}`, { method: "DELETE" });
      toast.success(`Role ${r.name} dihapus.`);
      qc.invalidateQueries({ queryKey: ["backoffice"] });
    } catch (err) {
      toast.error(err);
    } finally {
      setDeleting(null);
    }
  }

  return (
    <>
      <SectionCard
        title="Matriks akses menu"
        description="Centang menu yang boleh dibuka tiap role. Super Admin selalu mendapat semua menu."
        actions={
          <Button size="sm" onClick={() => open("new")}>
            <Plus className="h-4 w-4" /> Buat Role
          </Button>
        }
      >
        <div className="-mx-5 overflow-x-auto">
          <table className="w-full min-w-[820px] text-left text-[13px]">
            <thead className="border-y border-line bg-surface/60 text-[11px] tracking-wide text-navy-500 uppercase">
              <tr>
                <th className="px-5 py-2.5 font-medium">Role</th>
                {menus.map((m) => (
                  <th key={m.code} className="px-2 py-2.5 text-center font-medium">
                    {m.name}
                  </th>
                ))}
                <th className="px-5 py-2.5 text-right font-medium">Aksi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line">
              {(roles.data ?? []).map((r) => (
                <tr key={r.id} className="hover:bg-surface/40">
                  <td className="px-5 py-3">
                    <p className="flex items-center gap-1.5 font-semibold text-navy-900">
                      {r.is_system && <Lock className="h-3.5 w-3.5 text-navy-500" aria-label="Role sistem" />}
                      {r.name}
                    </p>
                    <p className="text-[11.5px] text-navy-500">
                      {r.code} · {r.admin_count} admin
                    </p>
                  </td>
                  {menus.map((m) => (
                    <td key={m.code} className="px-2 py-3 text-center">
                      {r.menus.includes(m.code) ? (
                        <span className="inline-flex h-5 w-5 items-center justify-center rounded-full bg-emerald-100 text-[11px] font-bold text-emerald-700" aria-label="Ya">
                          ✓
                        </span>
                      ) : (
                        <span className="text-navy-300" aria-label="Tidak">
                          —
                        </span>
                      )}
                    </td>
                  ))}
                  <td className="px-5 py-3 text-right whitespace-nowrap">
                    {!r.is_system && (
                      <div className="flex justify-end gap-1.5">
                        <Button size="sm" variant="outline" onClick={() => open(r)} aria-label={`Edit ${r.name}`}>
                          <Pencil className="h-3.5 w-3.5" />
                        </Button>
                        <Button size="sm" variant="outline" className="text-red-600" onClick={() => setDeleting(r)} aria-label={`Hapus ${r.name}`}>
                          <Trash2 className="h-3.5 w-3.5" />
                        </Button>
                      </div>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </SectionCard>

      <Modal
        open={editing !== null}
        onClose={() => setEditing(null)}
        title={editing === "new" ? "Buat Role Baru" : `Edit Role ${editing?.name ?? ""}`}
        wide
        footer={
          <>
            <Button variant="outline" onClick={() => setEditing(null)}>
              Batal
            </Button>
            <Button type="submit" form="role-form" loading={saving}>
              Simpan
            </Button>
          </>
        }
      >
        <form id="role-form" onSubmit={save} className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Field label="Kode role" htmlFor="r-code" hint="Huruf kapital, angka, underscore">
            <Input id="r-code" required disabled={editing !== "new"} value={form.code} onChange={(e) => setForm({ ...form, code: e.target.value.toUpperCase() })} placeholder="MARKETING" />
          </Field>
          <Field label="Nama role" htmlFor="r-name">
            <Input id="r-name" required value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
          </Field>
          <div className="sm:col-span-2">
            <Field label="Deskripsi" htmlFor="r-desc">
              <Textarea id="r-desc" rows={2} value={form.description} onChange={(e) => setForm({ ...form, description: e.target.value })} />
            </Field>
          </div>
          <div className="sm:col-span-2">
            <p className="mb-2 text-sm font-medium text-navy-700">Akses menu</p>
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
              {menus.map((m) => (
                <Checkbox
                  key={m.code}
                  label={m.name}
                  hint={m.code === "rbac" ? "Termasuk kelola admin & role — berikan dengan hati-hati" : m.group}
                  checked={form.menus.includes(m.code)}
                  onChange={(v) => setForm((f) => ({ ...f, menus: v ? [...f.menus, m.code] : f.menus.filter((x) => x !== m.code) }))}
                />
              ))}
            </div>
          </div>
        </form>
      </Modal>

      <ConfirmDialog
        open={!!deleting}
        onClose={() => setDeleting(null)}
        onConfirm={() => deleting && remove(deleting)}
        title="Hapus role?"
        description={deleting ? `Role ${deleting.name} akan dihapus. Role yang masih dipakai admin tidak bisa dihapus.` : ""}
        confirmLabel="Hapus"
        tone="danger"
      />
    </>
  );
}

/* ------------------------------------------------------------ audit */

function AuditTab() {
  const audit = useBoList<AuditEntry>(["audit"], "/audit");
  const columns: TableColumn<AuditEntry>[] = [
    { key: "time", header: "Waktu", sortValue: (a) => a.created_at, csvValue: (a) => a.created_at, render: (a) => <span className="text-[12px]">{formatDateTime(a.created_at)}</span> },
    { key: "admin", header: "Admin", sortValue: (a) => a.admin_email, render: (a) => <span>{a.admin_email || "—"}</span> },
    { key: "action", header: "Aksi", sortValue: (a) => a.action, render: (a) => <code className="rounded bg-surface px-1.5 py-0.5 text-[11.5px]">{a.action}</code> },
    { key: "target", header: "Target", sortValue: (a) => a.target, render: (a) => <span className="font-medium text-navy-900">{a.target || "—"}</span> },
    { key: "detail", header: "Detail", csvValue: (a) => a.detail, render: (a) => <span className="text-[12px] text-navy-500">{a.detail || "—"}</span> },
  ];
  return (
    <EnterpriseDataTable
      data={audit.data ?? []}
      columns={columns}
      getRowId={(a) => String(a.id)}
      isLoading={audit.isLoading}
      error={audit.error}
      onRetry={() => audit.refetch()}
      searchPlaceholder="Cari admin, aksi, atau target…"
      searchMatcher={(a, q) => `${a.admin_email} ${a.action} ${a.target} ${a.detail}`.toLowerCase().includes(q.toLowerCase())}
      exportFilename="provio-audit-backoffice.csv"
      defaultPageSize={20}
    />
  );
}
