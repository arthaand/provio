"use client";

import { ArrowRight, Check, Layers, ShieldCheck, Store, Users } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect } from "react";
import {
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
} from "@/components/enterprise/enterprise-ui";
import { useApprovalPolicies } from "@/features/settings/approval-api";
import { ApprovalSettingsCard } from "@/features/settings/approval-settings";
import { ChangePasswordCard } from "@/features/settings/change-password";
import { ProfitSoundSettingsCard } from "@/features/settings/profit-sound-settings";
import { QuarterlyAccessReviewCard } from "@/features/settings/quarterly-access-review";
import { SettingsNav } from "@/features/settings/settings-nav";
import { useCan, useSession } from "@/lib/auth/session";
import { ENTERPRISE_ROLES } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn, formatNumber } from "@/lib/utils/format";

export function SettingsView() {
  const me = useSession();
  const canManage = useCan("merchant:manage");
  const router = useRouter();
  const {
    stores,
    sellerInventoryMode,
    setSellerInventoryMode,
    userStoreAccessList,
  } = useSellerStores();

  useEffect(() => {
    if (!canManage) {
      router.replace("/profile");
    }
  }, [canManage, router]);

  const approvalPolicies = useApprovalPolicies().data ?? [];
  const approvalOn = approvalPolicies.filter((p) => p.enabled).length;
  const activeSellerName = me.seller_name || me.merchant_name || "PT Sentrix Seller Group";

  if (!canManage) {
    return null;
  }

  return (
    <div className="space-y-6">
      <SettingsNav />

      <EnterprisePageHeader
        category="SELLER GOVERNANCE · RBAC & APPROVAL SETTINGS"
        title="RBAC & Approval Settings"
        description="Atur alur persetujuan operasional (Dual-Control Approval), mode pengelolaan inventory Seller, matriks Role-Based Access Control, dan review akses triwulanan (ISO 27001 A.5.18)."
        actions={
          <Link
            href="/settings/members"
            className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white shadow-xs transition hover:bg-[#0062CC]"
          >
            <Users className="h-4 w-4" />
            <span>Kelola Member &amp; Undangan</span>
            <ArrowRight className="h-3.5 w-3.5" />
          </Link>
        }
      />

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label="Active Seller"
          value={activeSellerName}
          subtext={`${stores.length} Store terdaftar`}
          icon={<Store className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Enterprise Roles"
          value="9 Roles"
          subtext="Owner + 8 Role Operasional Non-Owner"
          icon={<Users className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Terdaftar di Seller"
          value={formatNumber(userStoreAccessList.length)}
          subtext="Kelola di menu Manajemen Member"
        />
        <EnterpriseKpiCard
          label="Approval Workflows"
          value={`${approvalOn} dari ${approvalPolicies.length || 3} modul`}
          subtext="Wajib approval (Dual-Control)"
          tone="emerald"
          icon={<ShieldCheck className="h-4 w-4" />}
        />
      </div>

      <ProfitSoundSettingsCard />

      {/* Dedicated Member Management Callout Card */}
      <div className="flex flex-wrap items-center justify-between gap-4 rounded-2xl border border-[#BFDBFE] bg-gradient-to-r from-[#EFF6FF] to-[#F8FAFC] p-5">
        <div className="max-w-2xl">
          <div className="flex items-center gap-2">
            <Users className="h-4 w-4 text-[#007AFF]" />
            <h2 className="text-[15px] font-bold text-[#0F172A]">
              Menu Khusus Manajemen Member, Store &amp; Fitur PROViO
            </h2>
          </div>
          <p className="mt-1 text-[12.5px] text-[#475569]">
            Tambah/undang member baru melalui verifikasi link email, ubah role operasional, atur cakupan Store tertentu maupun akses produk{" "}
            <strong>PROViO Inventory</strong>, <strong>PROViO Commerce</strong>, <strong>PROViO Procure</strong>,{" "}
            <strong>PROViO Insight</strong>, <strong>PROViO Growth</strong>, dan <strong>PROViO Finance</strong>, serta cabut akses staf di halaman khusus Manajemen Member.
          </p>
        </div>
        <Link
          href="/settings/members"
          className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#007AFF] bg-white px-4 text-[12.5px] font-bold text-[#007AFF] shadow-2xs transition hover:bg-[#007AFF] hover:text-white"
        >
          <span>Buka Manajemen Member</span>
          <ArrowRight className="h-3.5 w-3.5" />
        </Link>
      </div>

      <ApprovalSettingsCard />

      {/* ==================== 1. SELLER INVENTORY GOVERNANCE CONFIGURATION ==================== */}
      <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="max-w-2xl">
            <div className="flex items-center gap-2">
              <Layers className="h-4 w-4 text-[#007AFF]" />
              <h2 className="text-[15.5px] font-bold text-[#0B132B]">
                Konfigurasi Pengelolaan Inventory Seller
              </h2>
            </div>
            <p className="mt-1 text-[12.5px] text-[#64748B]">
              Tentukan apakah stok Seller dikelola secara <strong>Terpusat</strong> (satu saldo stok dipakai bersama oleh seluruh Store Seller) atau dipisahkan <strong>Berdasarkan Store &amp; Warehouse</strong>. Setiap Store juga dapat melakukan override mandiri di menu Seller Stores.
            </p>
          </div>
          <div className="inline-flex rounded-xl border border-[#CBD5E1] bg-[#F8FAFC] p-1">
            <button
              type="button"
              onClick={() => setSellerInventoryMode("CENTRALIZED")}
              className={cn(
                "rounded-lg px-3.5 py-2 text-[12.5px] font-bold transition",
                sellerInventoryMode === "CENTRALIZED"
                  ? "bg-[#007AFF] text-white shadow-xs"
                  : "text-[#475569] hover:bg-white",
              )}
            >
              Terpusat (Centralized Pool)
            </button>
            <button
              type="button"
              onClick={() => setSellerInventoryMode("BY_STORE_WAREHOUSE")}
              className={cn(
                "rounded-lg px-3.5 py-2 text-[12.5px] font-bold transition",
                sellerInventoryMode === "BY_STORE_WAREHOUSE"
                  ? "bg-[#007AFF] text-white shadow-xs"
                  : "text-[#475569] hover:bg-white",
              )}
            >
              Berdasarkan Store &amp; Warehouse
            </button>
          </div>
        </div>
      </div>

      {/* ==================== 2. QUARTERLY ACCESS REVIEW (ISO 27001 A.5.18) ==================== */}
      <QuarterlyAccessReviewCard activeMembersCount={userStoreAccessList.length} />

      {/* ==================== 3. ENTERPRISE ROLES TABLE ==================== */}
      <div className="overflow-hidden rounded-2xl border border-[#E6ECF5] bg-white">
        <div className="border-b border-[#EEF2F7] px-5 py-4">
          <h2 className="text-[15.5px] font-bold text-[#0B132B]">
            Matriks Role-Based Access Control
          </h2>
          <p className="text-[12.5px] text-[#64748B]">
            Setiap staf diberikan hak akses minimum sesuai fungsi operasional (Principle of Least Privilege).
          </p>
        </div>
        <div className="overflow-x-auto">
          <table className="w-full min-w-[780px] border-collapse text-left text-[13px]">
            <thead>
              <tr className="border-b border-[#EEF2F7] bg-[#F8FAFC] text-[11.5px] font-bold text-[#475569] uppercase">
                <th className="px-4 py-3">Role</th>
                <th className="px-4 py-3">Users</th>
                <th className="px-4 py-3">Operational Scope</th>
                <th className="px-4 py-3 text-center">Approve Adjustment</th>
                <th className="px-4 py-3 text-center">Approve Transfer</th>
                <th className="px-4 py-3 text-center">Credential Vault</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#F1F5F9]">
              {ENTERPRISE_ROLES.map((role) => {
                const count = userStoreAccessList.filter(
                  (u) => u.role === role.code || (role.code === "BUSINESS_OWNER" && u.role === "OWNER"),
                ).length;
                return (
                  <tr key={role.code} className="hover:bg-[#FAFBFD]">
                    <td className="px-4 py-3">
                      <p className="font-bold text-[#0F172A]">{role.name}</p>
                      <p className="font-mono text-[11px] text-[#007AFF]">{role.code}</p>
                    </td>
                    <td className="px-4 py-3 font-semibold">{count}</td>
                    <td className="max-w-md px-4 py-3 text-[12.5px] text-[#475569]">{role.scopeSummary}</td>
                    <td className="px-4 py-3 text-center">
                      {role.canApproveAdjustments ? (
                        <Check className="mx-auto h-4 w-4 text-[#059669]" />
                      ) : (
                        <span className="text-[#CBD5E1]">—</span>
                      )}
                    </td>
                    <td className="px-4 py-3 text-center">
                      {role.canApproveTransfers ? (
                        <Check className="mx-auto h-4 w-4 text-[#059669]" />
                      ) : (
                        <span className="text-[#CBD5E1]">—</span>
                      )}
                    </td>
                    <td className="px-4 py-3 text-center">
                      {role.canManageCredentials ? (
                        <Check className="mx-auto h-4 w-4 text-[#007AFF]" />
                      ) : (
                        <span className="text-[#CBD5E1]">—</span>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </div>

      {/* Mandatory Approval Workflows + Password Security */}
      <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
          <h2 className="text-[15.5px] font-bold text-[#0B132B]">Mandatory Dual-Control Approval Policies</h2>
          <p className="mt-1 text-[12.5px] text-[#64748B]">
            Database constraint memastikan penyetuju berbeda dari pengaju (<code>approved_by &lt;&gt; requested_by</code>).
          </p>
          <ul className="mt-4 divide-y divide-[#F1F5F9] text-[13px]">
            {[
              { name: "Stock Adjustment", rule: "Wajib disetujui Inventory Manager / Warehouse Manager" },
              { name: "Stock Transfer", rule: "Wajib disetujui Warehouse Manager sebelum barang dikirim" },
              { name: "Manual Reconciliation", rule: "Wajib disetujui Inventory Manager sebelum push override" },
              { name: "Inventory Write-Off", rule: "Wajib disetujui Finance Manager / Business Owner" },
            ].map((wf) => (
              <li key={wf.name} className="flex items-center justify-between gap-3 py-3">
                <div>
                  <p className="font-bold text-[#0F172A]">{wf.name}</p>
                  <p className="text-[12px] text-[#64748B]">{wf.rule}</p>
                </div>
                <EnterpriseStatusBadge status="ACTIVE" label="Enforced" />
              </li>
            ))}
          </ul>
        </div>

        <div>
          <ChangePasswordCard />
        </div>
      </div>
    </div>
  );
}
