"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Boxes,
  Check,
  Clock,
  Edit3,
  Landmark,
  Mail,
  Megaphone,
  RefreshCw,
  Search,
  ShieldCheck,
  ShoppingBag,
  Sparkles,
  Store,
  Trash2,
  UserCheck,
  UserMinus,
  UserPlus,
  Users,
} from "lucide-react";
import { useRouter } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import {
  ConfirmDialog,
  DetailDrawer,
  EnterpriseKpiCard,
  EnterprisePageHeader,
} from "@/components/enterprise/enterprise-ui";
import { SettingsNav } from "@/features/settings/settings-nav";
import { api, errorMessage } from "@/lib/api/client";
import type { ProvioModuleCode } from "@/lib/api/types";
import { useCan, useSession } from "@/lib/auth/session";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn, formatNumber } from "@/lib/utils/format";

export type MemberRow = {
  user_id: string;
  username?: string;
  email: string;
  role_code: string;
  role_name: string;
  status: "ACTIVE" | "INVITED" | "DISABLED" | string;
  store_access_scope: "ALL_STORES" | "SELECTED_STORES";
  allowed_store_codes: string[];
  allowed_modules: ProvioModuleCode[];
  invite_expires_at?: string;
  created_at: string;
  last_access_reviewed_at?: string;
};

export const INVITABLE_ROLES = [
  {
    code: "SUPER_ADMIN",
    label: "Operations Admin",
    summary: "Kelola operasional penuh pada modul & Store yang dipilih (bukan Owner, tanpa RBAC Settings)",
  },
  {
    code: "INVENTORY_MANAGER",
    label: "Inventory Manager",
    summary: "Kelola katalog, sinkronisasi stok, rekonsiliasi, dan approval operasional",
  },
  {
    code: "PURCHASING_MANAGER",
    label: "Purchasing Manager",
    summary: "Kelola supplier, Purchase Order, penerimaan barang (GRN), dan HPP / harga pokok",
  },
  {
    code: "PURCHASING_STAFF",
    label: "Purchasing Staff",
    summary: "Buat draft Purchase Order, pantau kedatangan barang, dan input penerimaan",
  },
  {
    code: "WAREHOUSE_MANAGER",
    label: "Warehouse Manager",
    summary: "Kelola gudang, stock opname, transfer antar gudang, dan mutasi stok",
  },
  {
    code: "WAREHOUSE_STAFF",
    label: "Warehouse Staff",
    summary: "Operasional stok harian, perhitungan opname, dan penerimaan fisik",
  },
  {
    code: "INVENTORY_ANALYST",
    label: "Inventory Analyst",
    summary: "Analitik stok, laporan pergerakan, rekonsiliasi, dan monitoring performa (Read-Only)",
  },
  {
    code: "FINANCE_MANAGER",
    label: "Finance Manager",
    summary: "Audit valuasi stok, HPP, profitabilitas channel, dan persetujuan rekonsiliasi",
  },
  {
    code: "AUDITOR",
    label: "Auditor (Read-Only)",
    summary: "Akses baca ke laporan, histori mutasi, dan log audit",
  },
] as const;

export const PROVIO_MODULES: {
  code: ProvioModuleCode;
  name: string;
  subtitle: string;
  badgeBg: string;
  badgeText: string;
  icon: typeof Boxes;
}[] = [
    {
      code: "PROVIO",
      name: "PROViO Inventory",
      subtitle: "Central Inventory, Warehouse, Stock Opname & Demand Engine",
      badgeBg: "bg-[#EFF6FF] border-[#BFDBFE]",
      badgeText: "text-[#1D4ED8]",
      icon: Boxes,
    },
    {
      code: "COMMERCE",
      name: "PROViO Commerce",
      subtitle: "Omnichannel, Marketplace Orders, Product & Inventory Sync, Pesanan Manual / Offline, Mode Kasir Cepat (Mini POS) & Returns",
      badgeBg: "bg-[#FFF7ED] border-[#FED7AA]",
      badgeText: "text-[#C2410C]",
      icon: Store,
    },
    {
      code: "PROCURE",
      name: "PROViO Procure",
      subtitle: "Suppliers, Purchase Orders (PO), Goods Receiving & Cost / HPP",
      badgeBg: "bg-[#ECFDF5] border-[#A7F3D0]",
      badgeText: "text-[#047857]",
      icon: ShoppingBag,
    },
    {
      code: "INSIGHT",
      name: "PROViO Insight",
      subtitle: "Business Intelligence, ProfitOS, SalesPro, OpsCore & RiskGuard",
      badgeBg: "bg-[#F5F3FF] border-[#DDD6FE]",
      badgeText: "text-[#6D28D9]",
      icon: Sparkles,
    },
    {
      code: "GROWTH",
      name: "PROViO Growth",
      subtitle: "PROViO AdEngine (Funnel, CPS, Ad Cost), AI Ads Automation & Approval Center",
      badgeBg: "bg-[#F0F9FF] border-[#BAE6FD]",
      badgeText: "text-[#0369A1]",
      icon: Megaphone,
    },
    {
      code: "FINANCE",
      name: "PROViO Finance",
      subtitle: "Finance Overview, Escrow & Settlements, Cost Management, Expense Ledger & Profit Calculator",
      badgeBg: "bg-[#ECFDF5] border-[#6EE7B7]",
      badgeText: "text-[#065F46]",
      icon: Landmark,
    },
  ];

type StatusFilter = "ALL" | "ACTIVE" | "INVITED" | "DISABLED";

export function MembersManagementView() {
  const me = useSession();
  const canManage = useCan("merchant:manage");
  const router = useRouter();
  const queryClient = useQueryClient();
  const { stores } = useSellerStores();

  useEffect(() => {
    if (!canManage) {
      router.replace("/profile");
    }
  }, [canManage, router]);

  const membersQuery = useQuery({
    queryKey: ["seller-members", me.merchant_id],
    queryFn: () => api<{ items: MemberRow[] }>("/seller/members"),
    enabled: canManage,
  });

  const subQuery = useQuery({
    queryKey: ["subscription"],
    queryFn: () =>
      api<{
        has_plan: boolean;
        plan_name: string;
        modules: string[];
        max_users: number;
        used_users: number;
        max_stores: number;
        used_stores: number;
      }>("/subscription"),
    staleTime: 60_000,
    enabled: canManage,
  });

  const sub = subQuery.data;
  const availableModules = useMemo(() => {
    if (sub?.has_plan && Array.isArray(sub.modules) && sub.modules.length > 0) {
      const allowed = new Set(sub.modules.map((m) => m.toUpperCase()));
      return PROVIO_MODULES.filter((pm) => allowed.has(pm.code.toUpperCase()));
    }
    return PROVIO_MODULES;
  }, [sub]);

  const maxUsers = sub?.has_plan ? sub.max_users || 0 : 0;
  const usedUsers = sub?.used_users ?? membersQuery.data?.items.length ?? 0;
  const userLimitReached = maxUsers > 0 && usedUsers >= maxUsers;

  const [search, setSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState<StatusFilter>("ALL");
  const [toast, setToast] = useState<{ tone: "ok" | "err"; msg: string } | null>(null);

  // Invite drawer state
  const [inviteOpen, setInviteOpen] = useState(false);
  const [inviteEmail, setInviteEmail] = useState("");
  const [inviteRole, setInviteRole] = useState<string>("INVENTORY_MANAGER");
  const [inviteScope, setInviteScope] = useState<"ALL_STORES" | "SELECTED_STORES">("ALL_STORES");
  const [inviteStoreCodes, setInviteStoreCodes] = useState<string[]>([]);
  const [inviteModules, setInviteModules] = useState<ProvioModuleCode[]>(["PROVIO"]);

  // Edit drawer state
  const [editTarget, setEditTarget] = useState<MemberRow | null>(null);
  const [editRole, setEditRole] = useState<string>("INVENTORY_MANAGER");
  const [editScope, setEditScope] = useState<"ALL_STORES" | "SELECTED_STORES">("ALL_STORES");
  const [editStoreCodes, setEditStoreCodes] = useState<string[]>([]);
  const [editModules, setEditModules] = useState<ProvioModuleCode[]>(["PROVIO"]);
  const [editStatus, setEditStatus] = useState<"ACTIVE" | "DISABLED">("ACTIVE");

  // Delete / revoke dialog state
  const [revokeTarget, setRevokeTarget] = useState<MemberRow | null>(null);

  const members = membersQuery.data?.items ?? [];

  const counts = useMemo(() => {
    const active = members.filter((m) => m.status === "ACTIVE").length;
    const invited = members.filter((m) => m.status === "INVITED").length;
    const disabled = members.filter((m) => m.status === "DISABLED").length;
    return { total: members.length, active, invited, disabled };
  }, [members]);

  const filteredMembers = useMemo(() => {
    const q = search.trim().toLowerCase();
    return members.filter((m) => {
      if (statusFilter !== "ALL" && m.status !== statusFilter) return false;
      if (!q) return true;
      return (
        m.email.toLowerCase().includes(q) ||
        (m.username ?? "").toLowerCase().includes(q) ||
        m.role_name.toLowerCase().includes(q) ||
        m.role_code.toLowerCase().includes(q)
      );
    });
  }, [members, search, statusFilter]);

  const inviteMutation = useMutation({
    mutationFn: () =>
      api<MemberRow>("/seller/members", {
        method: "POST",
        body: {
          email: inviteEmail.trim(),
          role_code: inviteRole,
          store_access_scope: inviteScope,
          allowed_store_codes: inviteScope === "SELECTED_STORES" ? inviteStoreCodes : [],
          allowed_modules: inviteModules,
        },
      }),
    onSuccess: async (created) => {
      await queryClient.invalidateQueries({ queryKey: ["seller-members"] });
      setInviteOpen(false);
      setInviteEmail("");
      setInviteRole("INVENTORY_MANAGER");
      setInviteScope("ALL_STORES");
      setInviteStoreCodes([]);
      setInviteModules(["PROVIO"]);
      setToast({
        tone: "ok",
        msg: `Tautan verifikasi undangan telah dikirim ke ${created.email}. Akun akan aktif setelah penerima mengklik link di email.`,
      });
    },
    onError: (err) => setToast({ tone: "err", msg: errorMessage(err) }),
  });

  const resendInviteMutation = useMutation({
    mutationFn: (userId: string) =>
      api<MemberRow>(`/seller/members/${encodeURIComponent(userId)}/resend-invite`, {
        method: "POST",
        body: {},
      }),
    onSuccess: async (updated) => {
      await queryClient.invalidateQueries({ queryKey: ["seller-members"] });
      setToast({
        tone: "ok",
        msg: `Email verifikasi undangan berhasil dikirim ulang ke ${updated.email}.`,
      });
    },
    onError: (err) => setToast({ tone: "err", msg: errorMessage(err) }),
  });

  const updateMemberMutation = useMutation({
    mutationFn: () => {
      if (!editTarget) throw new Error("Target member tidak dipilih");
      return api<MemberRow>(`/seller/members/${encodeURIComponent(editTarget.user_id)}`, {
        method: "PUT",
        body: {
          role_code: editRole,
          store_access_scope: editScope,
          allowed_store_codes: editScope === "SELECTED_STORES" ? editStoreCodes : [],
          allowed_modules: editModules,
          status: editTarget.status === "INVITED" ? undefined : editStatus,
        },
      });
    },
    onSuccess: async (updated) => {
      await queryClient.invalidateQueries({ queryKey: ["seller-members"] });
      setEditTarget(null);
      setToast({
        tone: "ok",
        msg: `Hak akses ${updated.email} berhasil diperbarui dan langsung berlaku secara real-time.`,
      });
    },
    onError: (err) => setToast({ tone: "err", msg: errorMessage(err) }),
  });

  const revokeMutation = useMutation({
    mutationFn: (userId: string) =>
      api(`/seller/members/${encodeURIComponent(userId)}`, {
        method: "DELETE",
        body: {},
      }),
    onSuccess: async () => {
      const removedEmail = revokeTarget?.email ?? "member";
      setRevokeTarget(null);
      await queryClient.invalidateQueries({ queryKey: ["seller-members"] });
      setToast({
        tone: "ok",
        msg: `Member ${removedEmail} berhasil dihapus dan seluruh sesi aktifnya dihentikan.`,
      });
    },
    onError: (err) => setToast({ tone: "err", msg: errorMessage(err) }),
  });

  function openEditDrawer(member: MemberRow) {
    setEditTarget(member);
    setEditRole(
      member.role_code === "OWNER" ? "SUPER_ADMIN" : member.role_code || "INVENTORY_MANAGER",
    );
    setEditScope(member.store_access_scope === "SELECTED_STORES" ? "SELECTED_STORES" : "ALL_STORES");
    setEditStoreCodes(member.allowed_store_codes ?? []);
    setEditModules(
      member.allowed_modules && member.allowed_modules.length > 0
        ? member.allowed_modules
        : ["PROVIO", "PROCURE", "INSIGHT", "GROWTH"],
    );
    setEditStatus(member.status === "DISABLED" ? "DISABLED" : "ACTIVE");
  }

  function toggleModuleList(
    current: ProvioModuleCode[],
    mod: ProvioModuleCode,
    setter: (next: ProvioModuleCode[]) => void,
  ) {
    const exists = current.includes(mod);
    if (exists && current.length === 1) {
      setToast({ tone: "err", msg: "Pilih minimal 1 fitur produk PROViO untuk member." });
      return;
    }
    const next = exists ? current.filter((m) => m !== mod) : [...current, mod];
    setter(next);
  }

  function toggleStoreList(
    current: string[],
    code: string,
    setter: (next: string[]) => void,
  ) {
    const exists = current.includes(code);
    const next = exists ? current.filter((c) => c !== code) : [...current, code];
    setter(next);
  }

  if (!canManage) {
    return null;
  }

  return (
    <div className="space-y-6">
      <SettingsNav />

      <EnterprisePageHeader
        category="ACCESS CONTROL · MEMBER & MODULE GOVERNANCE"
        title="Manajemen Member, Undangan Email & Hak Akses Modul"
        description="Undang anggota tim melalui tautan verifikasi email resmi PROViO, atur role operasional (non-Owner), pilih cakupan Store, serta batasi akses ke fitur PROViO Inventory, Commerce, Procure, Insight, Growth, dan Finance."
        actions={
          <button
            type="button"
            disabled={userLimitReached}
            title={
              userLimitReached
                ? `Batas ${maxUsers} user paket ${sub?.plan_name ?? ""} sudah tercapai.`
                : undefined
            }
            onClick={() => {
              const allowedCodes = availableModules.map((pm) => pm.code);
              if (allowedCodes.length > 0) {
                setInviteModules((prev) => {
                  const kept = prev.filter((c) => allowedCodes.includes(c));
                  return kept.length > 0 ? kept : [allowedCodes[0]];
                });
              }
              setInviteOpen(true);
            }}
            className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white shadow-xs transition hover:bg-[#0062CC] disabled:cursor-not-allowed disabled:opacity-50"
          >
            <UserPlus className="h-4 w-4" />
            <span>Undang Member Baru</span>
          </button>
        }
      />

      {toast && (
        <div
          className={cn(
            "flex items-center justify-between rounded-xl border px-4 py-2.5 text-[13px] font-medium",
            toast.tone === "ok"
              ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]"
              : "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]",
          )}
        >
          <span>{toast.msg}</span>
          <button type="button" onClick={() => setToast(null)} className="ml-3 text-xs underline">
            Tutup
          </button>
        </div>
      )}

      {userLimitReached && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[#FDE68A] bg-[#FFFBEB] px-4 py-2.5 text-[12.5px] font-medium text-[#92400E]">
          <span>
            Kuota user paket <strong>{sub?.plan_name}</strong> sudah penuh ({formatNumber(usedUsers)} /{" "}
            {formatNumber(maxUsers)} user). Upgrade paket untuk menambah member baru.
          </span>
        </div>
      )}

      {/* KPI Summary */}
      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label="Total Member"
          value={
            maxUsers > 0
              ? `${formatNumber(counts.total)} / ${formatNumber(maxUsers)}`
              : formatNumber(counts.total)
          }
          subtext={
            sub?.has_plan
              ? `Paket ${sub.plan_name} · ${maxUsers > 0 ? `maks. ${formatNumber(maxUsers)} user` : "Unlimited user"}`
              : `Pada ${me.seller_name || me.merchant_name || "Seller ini"}`
          }
          tone={userLimitReached ? "amber" : undefined}
          icon={<Users className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Member Aktif"
          value={formatNumber(counts.active)}
          subtext="Email terverifikasi & aktif"
          tone="emerald"
          icon={<UserCheck className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Menunggu Verifikasi"
          value={formatNumber(counts.invited)}
          subtext="Link aktivasi dikirim ke email"
          tone="amber"
          icon={<Mail className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Nonaktif / Ditangguhkan"
          value={formatNumber(counts.disabled)}
          subtext="Akses dicabut sementara"
          icon={<UserMinus className="h-4 w-4" />}
        />
      </div>

      {/* Filter & Search Bar + Member Table */}
      <div className="overflow-hidden rounded-2xl border border-[#E6ECF5] bg-white">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[#EEF2F7] px-5 py-4">
          <div className="flex flex-wrap items-center gap-1.5">
            {(
              [
                { id: "ALL", label: `Semua (${counts.total})` },
                { id: "ACTIVE", label: `Aktif (${counts.active})` },
                { id: "INVITED", label: `Menunggu Email (${counts.invited})` },
                { id: "DISABLED", label: `Nonaktif (${counts.disabled})` },
              ] as const
            ).map((tab) => (
              <button
                key={tab.id}
                type="button"
                onClick={() => setStatusFilter(tab.id)}
                className={cn(
                  "rounded-lg px-3 py-1.5 text-[12px] font-semibold transition",
                  statusFilter === tab.id
                    ? "bg-[#007AFF] text-white shadow-2xs"
                    : "bg-[#F8FAFC] text-[#475569] hover:bg-[#F1F5F9]",
                )}
              >
                {tab.label}
              </button>
            ))}
          </div>

          <div className="relative w-full sm:w-72">
            <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[#94A3B8]" />
            <input
              type="search"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Cari email, username, atau role..."
              className="h-9 w-full rounded-xl border border-[#CBD5E1] bg-white pr-3 pl-9 text-[12.5px] text-[#0F172A] focus:border-[#007AFF] focus:outline-none"
            />
          </div>
        </div>

        <div className="overflow-x-auto">
          <table className="w-full min-w-[1040px] border-collapse text-left text-[13px]">
            <thead>
              <tr className="border-b border-[#EEF2F7] bg-[#F8FAFC] text-[11px] font-bold tracking-wide text-[#475569] uppercase">
                <th className="px-4 py-3">Pengguna</th>
                <th className="px-4 py-3">Status Verifikasi</th>
                <th className="px-4 py-3">Role Jabatan</th>
                <th className="px-4 py-3">Akses Fitur PROViO</th>
                <th className="px-4 py-3">Cakupan Store</th>
                <th className="px-4 py-3 text-right">Aksi Kelola</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#F1F5F9]">
              {membersQuery.isLoading ? (
                <tr>
                  <td colSpan={6} className="px-4 py-10 text-center text-[13px] text-[#64748B]">
                    Memuat daftar member...
                  </td>
                </tr>
              ) : filteredMembers.length === 0 ? (
                <tr>
                  <td colSpan={6} className="px-4 py-10 text-center text-[13px] text-[#64748B]">
                    Tidak ada member yang sesuai filter pencarian.
                  </td>
                </tr>
              ) : (
                filteredMembers.map((m) => {
                  const isSelf = m.user_id === me.user_id;
                  const isOwner = m.role_code === "OWNER" || m.role_code === "BUSINESS_OWNER";
                  const mods =
                    m.allowed_modules && m.allowed_modules.length > 0
                      ? m.allowed_modules
                      : (["PROVIO", "COMMERCE", "PROCURE", "INSIGHT", "GROWTH", "FINANCE"] as ProvioModuleCode[]);

                  return (
                    <tr key={m.user_id} className="hover:bg-[#FAFBFD]">
                      {/* User info */}
                      <td className="px-4 py-3.5 align-top">
                        <div className="flex items-center gap-2">
                          <span className="font-bold text-[#0F172A]">
                            {m.username || m.email.split("@")[0]}
                          </span>
                          {isOwner && (
                            <span className="inline-flex items-center gap-1 rounded bg-[#FEF3C7] px-1.5 py-0.5 text-[10px] font-bold text-[#92400E]">
                              <ShieldCheck className="h-3 w-3" />
                              Owner
                            </span>
                          )}
                          {isSelf && (
                            <span className="rounded bg-[#E6F2FF] px-1.5 py-0.5 text-[10px] font-bold text-[#007AFF]">
                              Anda
                            </span>
                          )}
                        </div>
                        <p className="font-mono text-[11.5px] text-[#475569]">{m.email}</p>
                        <p className="mt-0.5 text-[10.5px] text-[#94A3B8]">
                          Ditambahkan:{" "}
                          {m.created_at
                            ? new Date(m.created_at).toLocaleDateString("id-ID", {
                              day: "2-digit",
                              month: "short",
                              year: "numeric",
                            })
                            : "—"}
                        </p>
                      </td>

                      {/* Verification & Account status */}
                      <td className="px-4 py-3.5 align-top">
                        {m.status === "ACTIVE" ? (
                          <span className="inline-flex items-center gap-1 rounded-full border border-[#A7F3D0] bg-[#ECFDF5] px-2.5 py-0.5 text-[11px] font-bold text-[#047857]">
                            <Check className="h-3 w-3" />
                            Aktif · Terverifikasi
                          </span>
                        ) : m.status === "INVITED" ? (
                          <div>
                            <span className="inline-flex items-center gap-1 rounded-full border border-[#FDE68A] bg-[#FFFBEB] px-2.5 py-0.5 text-[11px] font-bold text-[#B45309]">
                              <Clock className="h-3 w-3" />
                              Menunggu Klik Link Email
                            </span>
                            {m.invite_expires_at && (
                              <p className="mt-1 text-[10.5px] text-[#94A3B8]">
                                Berlaku s/d{" "}
                                {new Date(m.invite_expires_at).toLocaleString("id-ID", {
                                  day: "2-digit",
                                  month: "short",
                                  hour: "2-digit",
                                  minute: "2-digit",
                                })}
                              </p>
                            )}
                          </div>
                        ) : (
                          <span className="inline-flex items-center rounded-full border border-[#FECACA] bg-[#FEF2F2] px-2.5 py-0.5 text-[11px] font-bold text-[#DC2626]">
                            Dinonaktifkan
                          </span>
                        )}
                      </td>

                      {/* Role */}
                      <td className="px-4 py-3.5 align-top">
                        <p className="font-semibold text-[#0F172A]">
                          {isOwner ? "Business Owner" : m.role_name}
                        </p>
                        <p className="font-mono text-[10.5px] text-[#64748B]">{m.role_code}</p>
                      </td>

                      {/* Allowed PROViO Modules */}
                      <td className="px-4 py-3.5 align-top">
                        <div className="flex flex-wrap gap-1.5">
                          {availableModules.filter((pm) => isOwner || mods.includes(pm.code)).map(
                            (pm) => {
                              const Icon = pm.icon;
                              return (
                                <span
                                  key={pm.code}
                                  className={cn(
                                    "inline-flex items-center gap-1 rounded-lg border px-2 py-0.5 text-[11px] font-bold",
                                    pm.badgeBg,
                                    pm.badgeText,
                                  )}
                                >
                                  <Icon className="h-3 w-3" />
                                  {pm.name.replace("PROViO ", "")}
                                </span>
                              );
                            },
                          )}
                        </div>
                      </td>

                      {/* Store Scope */}
                      <td className="px-4 py-3.5 align-top">
                        {isOwner || m.store_access_scope !== "SELECTED_STORES" ? (
                          <span className="inline-flex items-center gap-1 rounded-lg bg-[#F1F5F9] px-2.5 py-1 text-[11.5px] font-semibold text-[#334155]">
                            <Store className="h-3 w-3 text-[#007AFF]" />
                            Semua Store ({stores.length})
                          </span>
                        ) : (
                          <div className="flex flex-wrap gap-1">
                            {(m.allowed_store_codes ?? []).map((code) => (
                              <span
                                key={code}
                                className="rounded-md border border-[#BFDBFE] bg-[#EFF6FF] px-2 py-0.5 font-mono text-[11px] font-bold text-[#007AFF]"
                              >
                                {code}
                              </span>
                            ))}
                          </div>
                        )}
                      </td>

                      {/* Actions */}
                      <td className="px-4 py-3.5 text-right align-top">
                        {isOwner ? (
                          <span className="text-[11.5px] font-medium text-[#94A3B8]">
                            Owner Utama
                          </span>
                        ) : (
                          <div className="inline-flex flex-wrap items-center justify-end gap-1.5">
                            {m.status === "INVITED" && (
                              <button
                                type="button"
                                disabled={resendInviteMutation.isPending}
                                onClick={() => resendInviteMutation.mutate(m.user_id)}
                                title="Kirim ulang tautan verifikasi undangan ke email"
                                className="inline-flex items-center gap-1 rounded-lg border border-[#BFDBFE] bg-[#EFF6FF] px-2.5 py-1.5 text-[11.5px] font-semibold text-[#1D4ED8] hover:bg-[#DBEAFE] disabled:opacity-50"
                              >
                                <RefreshCw className="h-3.5 w-3.5" />
                                <span>Kirim Ulang</span>
                              </button>
                            )}
                            <button
                              type="button"
                              onClick={() => openEditDrawer(m)}
                              className="inline-flex items-center gap-1 rounded-lg border border-[#CBD5E1] bg-white px-2.5 py-1.5 text-[11.5px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
                            >
                              <Edit3 className="h-3.5 w-3.5" />
                              <span>Edit</span>
                            </button>
                            {!isSelf && (
                              <button
                                type="button"
                                onClick={() => setRevokeTarget(m)}
                                className="inline-flex items-center gap-1 rounded-lg border border-[#FECACA] bg-[#FEF2F2] px-2.5 py-1.5 text-[11.5px] font-semibold text-[#DC2626] hover:bg-[#FEE2E2]"
                              >
                                <Trash2 className="h-3.5 w-3.5" />
                                <span>Hapus</span>
                              </button>
                            )}
                          </div>
                        )}
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
      </div>

      {/* ==================== DRAWER: UNDANG MEMBER BARU ==================== */}
      <DetailDrawer
        open={inviteOpen}
        onClose={() => {
          if (!inviteMutation.isPending) setInviteOpen(false);
        }}
        title="Undang Member Baru via Email"
        subtitle="Sistem akan mengirimkan tautan verifikasi sekali pakai ke email member untuk mengatur password & mengaktifkan akun."
      >
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (inviteModules.length === 0) {
              setToast({ tone: "err", msg: "Pilih minimal 1 fitur produk PROViO." });
              return;
            }
            if (inviteScope === "SELECTED_STORES" && inviteStoreCodes.length === 0) {
              setToast({ tone: "err", msg: "Pilih minimal 1 Store untuk cakupan Store Tertentu." });
              return;
            }
            inviteMutation.mutate();
          }}
          className="space-y-4"
        >
          <div className="rounded-xl border border-[#DBEAFE] bg-[#EFF6FF] px-3.5 py-2.5 text-[12px] text-[#1E40AF]">
            <strong>Kebijakan Non-Owner:</strong> Member yang diundang tidak diberikan akses{" "}
            <em>Owner</em> dan tidak menampilkan menu <em>RBAC &amp; Approval Settings</em>, melainkan
            menu <strong>Profil &amp; Ubah Password</strong> sesuai hak aksesnya.
          </div>

          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">
              Alamat Email Penerima Undangan *
            </label>
            <input
              type="email"
              required
              value={inviteEmail}
              onChange={(e) => setInviteEmail(e.target.value)}
              placeholder="nama.member@perusahaan.co.id"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px] focus:border-[#007AFF] focus:outline-none"
            />
          </div>

          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">
              Role Jabatan (RBAC) *
            </label>
            <select
              value={inviteRole}
              onChange={(e) => setInviteRole(e.target.value)}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] font-medium text-[#0F172A]"
            >
              {INVITABLE_ROLES.map((r) => (
                <option key={r.code} value={r.code}>
                  {r.label}
                </option>
              ))}
            </select>
            <p className="mt-1 text-[11.5px] text-[#64748B]">
              {INVITABLE_ROLES.find((r) => r.code === inviteRole)?.summary}
            </p>
          </div>

          {/* PROViO Product Modules Selection */}
          <div>
            <label className="mb-1.5 block text-[12px] font-semibold text-[#1E293B]">
              Akses Fitur / Modul Ekosistem PROViO *
            </label>
            <div className="space-y-2">
              {availableModules.map((pm) => {
                const checked = inviteModules.includes(pm.code);
                const Icon = pm.icon;
                return (
                  <button
                    key={pm.code}
                    type="button"
                    onClick={() => toggleModuleList(inviteModules, pm.code, setInviteModules)}
                    className={cn(
                      "flex w-full items-start gap-3 rounded-xl border p-3 text-left transition",
                      checked
                        ? "border-[#007AFF] bg-[#F0F7FF] shadow-2xs"
                        : "border-[#E2E8F0] bg-white hover:border-[#CBD5E1]",
                    )}
                  >
                    <span
                      className={cn(
                        "mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded border",
                        checked
                          ? "border-[#007AFF] bg-[#007AFF] text-white"
                          : "border-[#CBD5E1] bg-white",
                      )}
                    >
                      {checked && <Check className="h-3.5 w-3.5" />}
                    </span>
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-1.5">
                        <Icon className="h-3.5 w-3.5 text-[#007AFF]" />
                        <span className="text-[13px] font-bold text-[#0F172A]">{pm.name}</span>
                      </div>
                      <p className="mt-0.5 text-[11.5px] text-[#64748B]">{pm.subtitle}</p>
                    </div>
                  </button>
                );
              })}
            </div>
          </div>

          {/* Store Access Scope */}
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">
              Cakupan Akses Store *
            </label>
            <select
              value={inviteScope}
              onChange={(e) => {
                const next = e.target.value as "ALL_STORES" | "SELECTED_STORES";
                setInviteScope(next);
                if (next === "SELECTED_STORES" && inviteStoreCodes.length === 0 && stores[0]) {
                  setInviteStoreCodes([stores[0].storeCode]);
                }
              }}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] font-medium text-[#0F172A]"
            >
              <option value="ALL_STORES">Semua Store pada Seller ({stores.length} Store)</option>
              <option value="SELECTED_STORES" disabled={stores.length === 0}>
                Hanya Store yang Dipilih
              </option>
            </select>
          </div>

          {inviteScope === "SELECTED_STORES" && stores.length > 0 && (
            <div>
              <label className="mb-1.5 block text-[12px] font-semibold text-[#1E293B]">
                Pilih Store yang Diizinkan *
              </label>
              <div className="flex flex-wrap gap-2">
                {stores.map((st) => {
                  const active = inviteStoreCodes.includes(st.storeCode);
                  return (
                    <button
                      key={st.id}
                      type="button"
                      onClick={() => toggleStoreList(inviteStoreCodes, st.storeCode, setInviteStoreCodes)}
                      className={cn(
                        "rounded-lg border px-3 py-1.5 font-mono text-[12px] font-bold transition",
                        active
                          ? "border-[#007AFF] bg-[#E6F2FF] text-[#007AFF]"
                          : "border-[#CBD5E1] bg-white text-[#475569]",
                      )}
                    >
                      {active ? "✓ " : ""}
                      {st.storeCode} ({st.storeName})
                    </button>
                  );
                })}
              </div>
            </div>
          )}

          <button
            type="submit"
            disabled={inviteMutation.isPending}
            className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-xl bg-[#007AFF] text-[13px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
          >
            <Mail className="h-4 w-4" />
            <span>
              {inviteMutation.isPending
                ? "Mengirim Email Verifikasi..."
                : "Kirim Link Verifikasi ke Email"}
            </span>
          </button>
        </form>
      </DetailDrawer>

      {/* ==================== DRAWER: EDIT HAK AKSES MEMBER ==================== */}
      <DetailDrawer
        open={!!editTarget}
        onClose={() => {
          if (!updateMemberMutation.isPending) setEditTarget(null);
        }}
        title={`Edit Hak Akses · ${editTarget?.email ?? ""}`}
        subtitle="Perubahan role, Store, modul PROViO, dan status akun berlaku seketika pada setiap request API."
      >
        {editTarget && (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (editModules.length === 0) {
                setToast({ tone: "err", msg: "Pilih minimal 1 fitur produk PROViO." });
                return;
              }
              if (editScope === "SELECTED_STORES" && editStoreCodes.length === 0) {
                setToast({
                  tone: "err",
                  msg: "Pilih minimal 1 Store untuk cakupan Store Tertentu.",
                });
                return;
              }
              updateMemberMutation.mutate();
            }}
            className="space-y-4"
          >
            <div className="rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] px-3.5 py-2.5 text-[12px] text-[#334155]">
              <p className="font-bold text-[#0F172A]">{editTarget.email}</p>
              {editTarget.username && (
                <p className="text-[11.5px] text-[#64748B]">Username: @{editTarget.username}</p>
              )}
            </div>

            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">
                Role Jabatan (Non-Owner) *
              </label>
              <select
                value={editRole}
                onChange={(e) => setEditRole(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] font-medium text-[#0F172A]"
              >
                {INVITABLE_ROLES.map((r) => (
                  <option key={r.code} value={r.code}>
                    {r.label}
                  </option>
                ))}
              </select>
              <p className="mt-1 text-[11.5px] text-[#64748B]">
                {INVITABLE_ROLES.find((r) => r.code === editRole)?.summary}
              </p>
            </div>

            {/* Modules */}
            <div>
              <label className="mb-1.5 block text-[12px] font-semibold text-[#1E293B]">
                Akses Fitur / Modul PROViO *
              </label>
              <div className="space-y-2">
                {availableModules.map((pm) => {
                  const checked = editModules.includes(pm.code);
                  const Icon = pm.icon;
                  return (
                    <button
                      key={pm.code}
                      type="button"
                      onClick={() => toggleModuleList(editModules, pm.code, setEditModules)}
                      className={cn(
                        "flex w-full items-start gap-3 rounded-xl border p-3 text-left transition",
                        checked
                          ? "border-[#007AFF] bg-[#F0F7FF] shadow-2xs"
                          : "border-[#E2E8F0] bg-white hover:border-[#CBD5E1]",
                      )}
                    >
                      <span
                        className={cn(
                          "mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded border",
                          checked
                            ? "border-[#007AFF] bg-[#007AFF] text-white"
                            : "border-[#CBD5E1] bg-white",
                        )}
                      >
                        {checked && <Check className="h-3.5 w-3.5" />}
                      </span>
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center gap-1.5">
                          <Icon className="h-3.5 w-3.5 text-[#007AFF]" />
                          <span className="text-[13px] font-bold text-[#0F172A]">{pm.name}</span>
                        </div>
                        <p className="mt-0.5 text-[11.5px] text-[#64748B]">{pm.subtitle}</p>
                      </div>
                    </button>
                  );
                })}
              </div>
            </div>

            {/* Store Access */}
            <div>
              <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">
                Cakupan Akses Store *
              </label>
              <select
                value={editScope}
                onChange={(e) => {
                  const next = e.target.value as "ALL_STORES" | "SELECTED_STORES";
                  setEditScope(next);
                  if (next === "SELECTED_STORES" && editStoreCodes.length === 0 && stores[0]) {
                    setEditStoreCodes([stores[0].storeCode]);
                  }
                }}
                className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] font-medium text-[#0F172A]"
              >
                <option value="ALL_STORES">Semua Store pada Seller ({stores.length} Store)</option>
                <option value="SELECTED_STORES" disabled={stores.length === 0}>
                  Hanya Store yang Dipilih
                </option>
              </select>
            </div>

            {editScope === "SELECTED_STORES" && stores.length > 0 && (
              <div>
                <label className="mb-1.5 block text-[12px] font-semibold text-[#1E293B]">
                  Pilih Store yang Diizinkan *
                </label>
                <div className="flex flex-wrap gap-2">
                  {stores.map((st) => {
                    const active = editStoreCodes.includes(st.storeCode);
                    return (
                      <button
                        key={st.id}
                        type="button"
                        onClick={() => toggleStoreList(editStoreCodes, st.storeCode, setEditStoreCodes)}
                        className={cn(
                          "rounded-lg border px-3 py-1.5 font-mono text-[12px] font-bold transition",
                          active
                            ? "border-[#007AFF] bg-[#E6F2FF] text-[#007AFF]"
                            : "border-[#CBD5E1] bg-white text-[#475569]",
                        )}
                      >
                        {active ? "✓ " : ""}
                        {st.storeCode} ({st.storeName})
                      </button>
                    );
                  })}
                </div>
              </div>
            )}

            {/* Account Status (only when already verified) */}
            {editTarget.status !== "INVITED" && (
              <div>
                <label className="mb-1 block text-[12px] font-semibold text-[#1E293B]">
                  Status Keanggotaan
                </label>
                <select
                  value={editStatus}
                  onChange={(e) => setEditStatus(e.target.value as "ACTIVE" | "DISABLED")}
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] font-medium text-[#0F172A]"
                >
                  <option value="ACTIVE">Aktif (Dapat mengakses sistem)</option>
                  <option value="DISABLED">Nonaktifkan Sementara (Hentikan seluruh sesi)</option>
                </select>
              </div>
            )}

            <button
              type="submit"
              disabled={updateMemberMutation.isPending}
              className="h-10 w-full rounded-xl bg-[#007AFF] text-[13px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
            >
              {updateMemberMutation.isPending ? "Menyimpan Perubahan..." : "Simpan Hak Akses Member"}
            </button>
          </form>
        )}
      </DetailDrawer>

      {/* ==================== CONFIRM DELETE / REVOKE MEMBER ==================== */}
      <ConfirmDialog
        open={!!revokeTarget}
        onClose={() => {
          if (!revokeMutation.isPending) setRevokeTarget(null);
        }}
        title={`Hapus Member · ${revokeTarget?.email ?? ""}`}
        description={
          revokeTarget
            ? revokeTarget.status === "INVITED"
              ? `Undangan untuk "${revokeTarget.email}" akan dibatalkan sehingga tautan verifikasi di email tidak dapat digunakan lagi.`
              : `Seluruh hak akses "${revokeTarget.email}" (${revokeTarget.role_name}) pada Seller ini akan dihapus permanen, sesi aktifnya dihentikan seketika, dan dicatat ke Audit Log.`
            : ""
        }
        confirmLabel={revokeMutation.isPending ? "Menghapus..." : "Hapus & Cabut Akses"}
        onConfirm={() => {
          if (!revokeTarget || revokeMutation.isPending) return;
          revokeMutation.mutate(revokeTarget.user_id);
        }}
      />
    </div>
  );
}
