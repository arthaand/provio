"use client";

import { Boxes, CheckCircle2, Landmark, Mail, ShieldCheck, ShoppingBag, Sparkles, Store, User } from "lucide-react";
import { EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { ChangePasswordCard } from "@/features/settings/change-password";
import { ProfitSoundSettingsCard } from "@/features/settings/profit-sound-settings";
import { SettingsNav } from "@/features/settings/settings-nav";
import type { ProvioModuleCode } from "@/lib/api/types";
import { useCan, useSession } from "@/lib/auth/session";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn } from "@/lib/utils/format";

const MODULE_INFO: {
  code: ProvioModuleCode;
  name: string;
  desc: string;
  icon: typeof Boxes;
  activeClass: string;
}[] = [
    {
      code: "PROVIO",
      name: "PROViO Inventory",
      desc: "Central Inventory, Warehouse, Stock Opname & Demand Engine",
      icon: Boxes,
      activeClass: "border-[#BFDBFE] bg-[#EFF6FF] text-[#1D4ED8]",
    },
    {
      code: "COMMERCE",
      name: "PROViO Commerce",
      desc: "Omnichannel, Marketplace Orders, Product & Inventory Sync, Pesanan Manual / Offline, Mode Kasir Cepat (Mini POS) & Retur",
      icon: Store,
      activeClass: "border-[#FED7AA] bg-[#FFF7ED] text-[#C2410C]",
    },
    {
      code: "PROCURE",
      name: "PROViO Procure",
      desc: "Suppliers, Purchase Orders (PO), Goods Receiving & Cost / HPP",
      icon: ShoppingBag,
      activeClass: "border-[#A7F3D0] bg-[#ECFDF5] text-[#047857]",
    },
    {
      code: "INSIGHT",
      name: "PROViO Insight",
      desc: "Consolidated Analytics, ProfitOS, SalesPro, OpsCore & RiskGuard",
      icon: Sparkles,
      activeClass: "border-[#DDD6FE] bg-[#F5F3FF] text-[#6D28D9]",
    },
    {
      code: "GROWTH",
      name: "PROViO Growth",
      desc: "PROViO AdEngine (Funnel, CPS, Ad Cost), AI Ads Automation, Profit Optimization & Approval Center",
      icon: Sparkles,
      activeClass: "border-[#BAE6FD] bg-[#F0F9FF] text-[#0369A1]",
    },
    {
      code: "FINANCE",
      name: "PROViO Finance",
      desc: "Finance Overview, Escrow & Settlements, Cost Management, Expense Ledger & Profit Calculator",
      icon: Landmark,
      activeClass: "border-[#6EE7B7] bg-[#ECFDF5] text-[#065F46]",
    },
  ];

export function ProfileView() {
  const me = useSession();
  const canManage = useCan("merchant:manage");
  const { visibleStores } = useSellerStores();

  const isOwner = me.is_owner ?? canManage;
  const roleLabel = isOwner ? "Business Owner" : me.role_name || me.role_code || "Member";
  const sellerName = me.seller_name || me.merchant_name || "Organisasi Seller PROViO";
  const allowedModules: ProvioModuleCode[] =
    !me.allowed_modules || me.allowed_modules.length === 0
      ? ["PROVIO", "COMMERCE", "PROCURE", "INSIGHT", "GROWTH", "FINANCE"]
      : me.allowed_modules;
  const storeScope = isOwner ? "ALL_STORES" : me.store_access_scope ?? "ALL_STORES";
  const storeCodes = me.allowed_store_codes ?? [];

  return (
    <div className="space-y-6">
      {canManage && <SettingsNav />}

      <EnterprisePageHeader
        category="PROFIL AKUN · KEAMANAN & HAK AKSES"
        title="Profil & Pengaturan Kata Sandi"
        description="Informasi identitas akun Anda, rincian cakupan Store dan modul PROViO yang diizinkan, serta pengelolaan perubahan kata sandi."
      />

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
        {/* Left Column: Account Identity, Store Access & Module Access */}
        <div className="space-y-5 lg:col-span-7">
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
            <div className="flex items-center gap-3.5 border-b border-[#F1F5F9] pb-4">
              <div className="flex h-12 w-12 shrink-0 items-center justify-center rounded-2xl bg-[#007AFF] text-[18px] font-extrabold text-white">
                {(me.email || roleLabel).charAt(0).toUpperCase()}
              </div>
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <h2 className="truncate text-[16px] font-bold text-[#0F172A]">
                    {me.username || (me.email ? me.email.split("@")[0] : roleLabel)}
                  </h2>
                  <span className="inline-flex items-center gap-1 rounded-full border border-[#BFDBFE] bg-[#EFF6FF] px-2.5 py-0.5 text-[11px] font-bold text-[#1D4ED8]">
                    <ShieldCheck className="h-3 w-3" />
                    {roleLabel}
                  </span>
                </div>
                <p className="mt-0.5 truncate text-[12.5px] text-[#64748B]">{sellerName}</p>
              </div>
            </div>

            <dl className="mt-4 grid grid-cols-1 gap-3.5 text-[13px] sm:grid-cols-2">
              <div className="rounded-xl border border-[#F1F5F9] bg-[#F8FAFC] p-3">
                <dt className="flex items-center gap-1.5 text-[11.5px] font-semibold text-[#64748B]">
                  <Mail className="h-3.5 w-3.5" />
                  Email Terdaftar
                </dt>
                <dd className="mt-1 truncate font-mono font-semibold text-[#0F172A]">
                  {me.email || "—"}
                </dd>
              </div>

              <div className="rounded-xl border border-[#F1F5F9] bg-[#F8FAFC] p-3">
                <dt className="flex items-center gap-1.5 text-[11.5px] font-semibold text-[#64748B]">
                  <User className="h-3.5 w-3.5" />
                  Username
                </dt>
                <dd className="mt-1 truncate font-mono font-semibold text-[#0F172A]">
                  {me.username ? `@${me.username}` : "Menggunakan Email"}
                </dd>
              </div>

              <div className="rounded-xl border border-[#F1F5F9] bg-[#F8FAFC] p-3 sm:col-span-2">
                <dt className="flex items-center gap-1.5 text-[11.5px] font-semibold text-[#64748B]">
                  <Store className="h-3.5 w-3.5 text-[#007AFF]" />
                  Cakupan Akses Store
                </dt>
                <dd className="mt-1.5">
                  {storeScope === "SELECTED_STORES" && storeCodes.length > 0 ? (
                    <div className="flex flex-wrap gap-1.5">
                      {storeCodes.map((code) => (
                        <span
                          key={code}
                          className="rounded-lg border border-[#BFDBFE] bg-[#EFF6FF] px-2.5 py-1 font-mono text-[12px] font-bold text-[#007AFF]"
                        >
                          {code}
                        </span>
                      ))}
                    </div>
                  ) : (
                    <span className="inline-flex items-center gap-1.5 rounded-lg bg-[#ECFDF5] px-2.5 py-1 text-[12px] font-bold text-[#047857]">
                      <CheckCircle2 className="h-3.5 w-3.5" />
                      Semua Store pada {sellerName} ({visibleStores.length} Store)
                    </span>
                  )}
                </dd>
              </div>
            </dl>
          </div>

          {/* Granted PROViO Suites */}
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
            <h3 className="text-[15px] font-bold text-[#0F172A]">
              Hak Akses Modul Ekosistem PROViO
            </h3>
            <p className="mt-0.5 text-[12.5px] text-[#64748B]">
              Modul produk yang aktif dan dapat diakses menggunakan akun Anda saat ini.
            </p>
            <div className="mt-3.5 space-y-2.5">
              {MODULE_INFO.map((m) => {
                const enabled = allowedModules.includes(m.code);
                const Icon = m.icon;
                return (
                  <div
                    key={m.code}
                    className={cn(
                      "flex items-center justify-between gap-3 rounded-xl border p-3.5",
                      enabled
                        ? "border-[#E2E8F0] bg-[#FAFBFD]"
                        : "border-[#F1F5F9] bg-[#F8FAFC] opacity-55",
                    )}
                  >
                    <div className="flex items-start gap-3">
                      <span
                        className={cn(
                          "mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border",
                          enabled ? m.activeClass : "border-[#E2E8F0] bg-white text-[#94A3B8]",
                        )}
                      >
                        <Icon className="h-4 w-4" />
                      </span>
                      <div>
                        <p className="text-[13.5px] font-bold text-[#0F172A]">{m.name}</p>
                        <p className="text-[11.5px] text-[#64748B]">{m.desc}</p>
                      </div>
                    </div>
                    <span
                      className={cn(
                        "shrink-0 rounded-full px-2.5 py-0.5 text-[11px] font-bold",
                        enabled
                          ? "bg-[#ECFDF5] text-[#047857]"
                          : "bg-[#F1F5F9] text-[#94A3B8]",
                      )}
                    >
                      {enabled ? "Diizinkan" : "Tidak Diizinkan"}
                    </span>
                  </div>
                );
              })}
            </div>
          </div>
        </div>

        {/* Right Column: Change Password Card */}
        <div className="lg:col-span-5">
          <ChangePasswordCard />
        </div>
      </div>

      <ProfitSoundSettingsCard />
    </div>
  );
}
