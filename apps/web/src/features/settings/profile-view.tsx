"use client";

import { Boxes, CheckCircle2, Landmark, Mail, ShieldCheck, ShoppingBag, Sparkles, Store, User } from "lucide-react";
import { EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { StoreLogo } from "@/features/stores/store-logo";
import { ChangePasswordCard } from "@/features/settings/change-password";
import { ProfitSoundSettingsCard } from "@/features/settings/profit-sound-settings";
import { SettingsNav } from "@/features/settings/settings-nav";
import type { ProvioModuleCode } from "@/lib/api/types";
import { useCan, useSession } from "@/lib/auth/session";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

const MODULE_INFO: {
  code: ProvioModuleCode;
  name: string;
  desc: { id: string; en: string };
  icon: typeof Boxes;
  activeClass: string;
}[] = [
  {
    code: "PROVIO",
    name: "PROViO Inventory",
    desc: {
      id: "Stok pusat, gudang, stock opname & perkiraan permintaan",
      en: "Central stock, warehouses, stock counts & demand forecasting",
    },
    icon: Boxes,
    activeClass: "border-[#BFDBFE] bg-[#EFF6FF] text-[#1D4ED8]",
  },
  {
    code: "COMMERCE",
    name: "PROViO Commerce",
    desc: {
      id: "Pesanan marketplace, sinkronisasi produk & stok, pesanan offline, kasir & retur",
      en: "Marketplace orders, product & stock sync, offline orders, cashier & returns",
    },
    icon: Store,
    activeClass: "border-[#FED7AA] bg-[#FFF7ED] text-[#C2410C]",
  },
  {
    code: "PROCURE",
    name: "PROViO Procure",
    desc: { id: "Supplier, purchase order, penerimaan barang & HPP", en: "Suppliers, purchase orders, goods receiving & COGS" },
    icon: ShoppingBag,
    activeClass: "border-[#A7F3D0] bg-[#ECFDF5] text-[#047857]",
  },
  {
    code: "INSIGHT",
    name: "PROViO Insight",
    desc: { id: "Analitik gabungan, laba, penjualan & risiko", en: "Consolidated analytics, profit, sales & risk" },
    icon: Sparkles,
    activeClass: "border-[#DDD6FE] bg-[#F5F3FF] text-[#6D28D9]",
  },
  {
    code: "GROWTH",
    name: "PROViO Growth",
    desc: { id: "Iklan, otomasi iklan, optimasi laba & persetujuan", en: "Ads, ads automation, profit optimisation & approvals" },
    icon: Sparkles,
    activeClass: "border-[#BAE6FD] bg-[#F0F9FF] text-[#0369A1]",
  },
  {
    code: "FINANCE",
    name: "PROViO Finance",
    desc: { id: "Ringkasan keuangan, escrow, biaya & kalkulator laba", en: "Finance overview, escrow, costs & profit calculator" },
    icon: Landmark,
    activeClass: "border-[#6EE7B7] bg-[#ECFDF5] text-[#065F46]",
  },
];

export function ProfileView() {
  const { t, locale } = useLocale();
  const me = useSession();
  const canManage = useCan("merchant:manage");
  const { visibleStores } = useSellerStores();

  const isOwner = me.is_owner ?? canManage;
  const roleLabel = isOwner ? t("Pemilik bisnis", "Business owner") : me.role_name || me.role_code || t("Anggota", "Member");
  const sellerName = me.seller_name || me.merchant_name || t("Organisasi seller PROViO", "PROViO seller organisation");
  const displayName = me.username || (me.email ? me.email.split("@")[0] : roleLabel);
  const allowedModules: ProvioModuleCode[] =
    !me.allowed_modules || me.allowed_modules.length === 0
      ? ["PROVIO", "COMMERCE", "PROCURE", "INSIGHT", "GROWTH", "FINANCE"]
      : me.allowed_modules;
  const storeScope = isOwner ? "ALL_STORES" : (me.store_access_scope ?? "ALL_STORES");
  const storeCodes = me.allowed_store_codes ?? [];
  const activeCount = MODULE_INFO.filter((m) => allowedModules.includes(m.code)).length;
  // Stores this account may open: every store of the seller, or only the assigned store codes.
  const limited = storeScope === "SELECTED_STORES" && storeCodes.length > 0;
  const assigned = new Set(storeCodes.map((c) => c.toUpperCase()));
  const accessibleStores = limited ? visibleStores.filter((st) => assigned.has(st.storeCode.toUpperCase())) : visibleStores;
  const unknownCodes = limited ? storeCodes.filter((c) => !visibleStores.some((st) => st.storeCode.toUpperCase() === c.toUpperCase())) : [];
  const dateLocale = locale === "en" ? "en-GB" : "id-ID";

  return (
    <div className="space-y-6 max-sm:space-y-3">
      {canManage && <SettingsNav />}

      <EnterprisePageHeader
        category={t("PROFIL AKUN · KEAMANAN & HAK AKSES", "ACCOUNT PROFILE · SECURITY & ACCESS")}
        title={t("Profil & kata sandi", "Profile & password")}
        description={t(
          "Identitas akun, toko dan modul PROViO yang boleh Anda akses, serta pengaturan kata sandi.",
          "Your account identity, the stores and PROViO modules you can access, and your password.",
        )}
      />

      <div className="grid grid-cols-1 gap-6 max-sm:gap-3 lg:grid-cols-12">
        <div className="space-y-5 max-sm:space-y-3 lg:col-span-7">
          {/* Identity */}
          <div className="overflow-hidden rounded-2xl border border-[#E6ECF5] bg-white">
            <div className="flex items-center gap-3.5 bg-gradient-to-br from-[#EEF6FF] via-white to-white p-5 max-sm:p-4">
              <div className="flex h-14 w-14 shrink-0 items-center justify-center rounded-2xl bg-gradient-to-br from-[#3B9BFF] to-[#0052CC] text-[20px] font-extrabold text-white shadow-[0_8px_20px_-8px_rgba(0,122,255,0.7)] max-sm:h-12 max-sm:w-12 max-sm:text-[18px]">
                {(me.email || roleLabel).charAt(0).toUpperCase()}
              </div>
              <div className="min-w-0 flex-1">
                <h2 className="truncate text-[17px] font-bold text-[#0F172A] max-sm:text-[16px]">{displayName}</h2>
                <p className="truncate text-[12.5px] text-[#64748B]">{sellerName}</p>
                <span className="mt-1.5 inline-flex items-center gap-1 rounded-full border border-[#BFDBFE] bg-[#EFF6FF] px-2.5 py-0.5 text-[11px] font-bold text-[#1D4ED8]">
                  <ShieldCheck className="h-3 w-3" />
                  {roleLabel}
                </span>
              </div>
            </div>

            <dl className="divide-y divide-[#F1F5F9] border-t border-[#F1F5F9] text-[13px]">
              <div className="flex items-center gap-3 px-5 py-3 max-sm:px-4">
                <dt className="flex w-32 shrink-0 items-center gap-2 text-[12px] font-semibold text-[#64748B] max-sm:w-24">
                  <Mail className="h-4 w-4 text-[#94A3B8]" />
                  {t("Email", "Email")}
                </dt>
                <dd className="min-w-0 flex-1 truncate font-medium text-[#0F172A]" title={me.email || ""}>
                  {me.email || "—"}
                </dd>
              </div>
              <div className="flex items-center gap-3 px-5 py-3 max-sm:px-4">
                <dt className="flex w-32 shrink-0 items-center gap-2 text-[12px] font-semibold text-[#64748B] max-sm:w-24">
                  <User className="h-4 w-4 text-[#94A3B8]" />
                  Username
                </dt>
                <dd className="min-w-0 flex-1 truncate font-medium text-[#0F172A]">
                  {me.username ? `@${me.username}` : t("Memakai email", "Uses email")}
                </dd>
              </div>
              <div className="flex items-start gap-3 px-5 py-3 max-sm:px-4">
                <dt className="flex w-32 shrink-0 items-center gap-2 pt-0.5 text-[12px] font-semibold text-[#64748B] max-sm:w-24">
                  <Store className="h-4 w-4 text-[#007AFF]" />
                  {t("Akses toko", "Store access")}
                </dt>
                <dd className="min-w-0 flex-1">
                  {limited ? (
                    <span className="inline-flex items-center gap-1.5 rounded-lg bg-[#EFF6FF] px-2.5 py-1 text-[12px] font-semibold text-[#1D4ED8]">
                      <Store className="h-3.5 w-3.5 shrink-0" />
                      {t("Toko tertentu ({n} toko)", "Selected stores ({n})", { n: storeCodes.length })}
                    </span>
                  ) : (
                    <span className="inline-flex items-center gap-1.5 rounded-lg bg-[#ECFDF5] px-2.5 py-1 text-[12px] font-semibold text-[#047857]">
                      <CheckCircle2 className="h-3.5 w-3.5 shrink-0" />
                      {t("Semua toko ({n})", "All stores ({n})", { n: visibleStores.length })}
                    </span>
                  )}
                </dd>
              </div>
            </dl>
          </div>

          {/* Store access detail */}
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 max-sm:p-4">
            <div className="flex items-start justify-between gap-3">
              <div className="min-w-0">
                <h3 className="text-[15px] font-bold text-[#0F172A]">{t("Toko yang bisa diakses", "Stores you can access")}</h3>
                <p className="mt-0.5 text-[12.5px] text-[#64748B]">
                  {limited
                    ? t(
                        "Akun ini hanya bisa membuka toko di bawah. Data toko lain tidak ditampilkan.",
                        "This account can only open the stores below. Other stores' data is hidden.",
                      )
                    : isOwner
                      ? t("Sebagai pemilik, Anda bisa membuka semua toko, termasuk toko baru.", "As the owner you can open every store, including new ones.")
                      : t("Akun ini bisa membuka semua toko, termasuk toko baru.", "This account can open every store, including new ones.")}
                </p>
              </div>
              <span
                className={cn(
                  "shrink-0 rounded-full px-2.5 py-0.5 text-[11.5px] font-bold",
                  limited ? "bg-[#EFF6FF] text-[#1D4ED8]" : "bg-[#ECFDF5] text-[#047857]",
                )}
              >
                {limited ? t("Terbatas", "Limited") : t("Semua", "All")}
              </span>
            </div>

            {accessibleStores.length === 0 && unknownCodes.length === 0 ? (
              <p className="mt-3 rounded-xl border border-dashed border-[#E2E8F0] px-3 py-4 text-center text-[12.5px] text-[#64748B]">
                {t("Belum ada toko.", "No stores yet.")}
              </p>
            ) : (
              <ul className="mt-3 divide-y divide-[#F1F5F9] overflow-hidden rounded-xl border border-[#EEF2F7]">
                {accessibleStores.map((st) => {
                  const active = st.status === "ACTIVE";
                  const channels = [...new Set(st.marketplaces.map((m) => m.channel))];
                  return (
                    <li key={st.id} className="flex items-center gap-3 px-3 py-2.5">
                      <StoreLogo
                        src={st.logoUrl}
                        alt={st.storeName}
                        className="h-10 w-10 overflow-hidden rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] text-[#94A3B8]"
                      />
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center gap-2">
                          <p className="truncate text-[13px] font-semibold text-[#0F172A]">{st.storeName}</p>
                          <span
                            className={cn(
                              "shrink-0 rounded-full px-1.5 py-px text-[10px] font-bold",
                              active ? "bg-[#ECFDF5] text-[#047857]" : "bg-[#FEF3C7] text-[#B45309]",
                            )}
                          >
                            {active ? t("Aktif", "Active") : t("Nonaktif", "Paused")}
                          </span>
                        </div>
                        <p className="truncate text-[11.5px] text-[#64748B]">
                          <span className="font-mono font-semibold text-[#007AFF]">{st.storeCode}</span>
                          {st.createdAt &&
                            ` · ${t("sejak {d}", "since {d}", {
                              d: new Date(st.createdAt).toLocaleDateString(dateLocale, { day: "numeric", month: "short", year: "numeric" }),
                            })}`}
                        </p>
                      </div>
                      <div className="flex shrink-0 flex-col items-end gap-1">
                        {channels.length > 0 ? (
                          <span className="flex items-center -space-x-1">
                            {channels.map((ch) => (
                              <ChannelBadge key={ch} channel={ch} className="h-5 w-5 rounded-md ring-2 ring-white" />
                            ))}
                          </span>
                        ) : null}
                        <span className="text-[10.5px] text-[#94A3B8]">
                          {st.marketplaces.length > 0
                            ? t("{n} akun", "{n} accounts", { n: st.marketplaces.length })
                            : t("Belum ada akun", "No accounts")}
                        </span>
                      </div>
                    </li>
                  );
                })}
                {unknownCodes.map((code) => (
                  <li key={code} className="flex items-center gap-3 px-3 py-2.5 opacity-70">
                    <StoreLogo alt={code} className="h-10 w-10 rounded-xl border border-dashed border-[#E2E8F0] text-[#CBD5E1]" />
                    <div className="min-w-0 flex-1">
                      <p className="truncate font-mono text-[12.5px] font-semibold text-[#475569]">{code}</p>
                      <p className="text-[11px] text-[#94A3B8]">{t("Toko tidak ditemukan atau sudah dihapus", "Store not found or deleted")}</p>
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </div>

          {/* Modules */}
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 max-sm:p-4">
            <div className="flex items-start justify-between gap-3">
              <div className="min-w-0">
                <h3 className="text-[15px] font-bold text-[#0F172A]">{t("Akses modul PROViO", "PROViO module access")}</h3>
                <p className="mt-0.5 text-[12.5px] text-[#64748B] max-sm:hidden">
                  {t("Modul yang aktif untuk akun Anda saat ini.", "Modules currently active for your account.")}
                </p>
              </div>
              <span className="shrink-0 rounded-full bg-[#ECFDF5] px-2.5 py-0.5 text-[11.5px] font-bold text-[#047857]">
                {activeCount}/{MODULE_INFO.length}
              </span>
            </div>

            {/* Desktop: list with descriptions */}
            <div className="mt-3.5 space-y-2.5 max-sm:hidden">
              {MODULE_INFO.map((m) => {
                const enabled = allowedModules.includes(m.code);
                const Icon = m.icon;
                return (
                  <div
                    key={m.code}
                    className={cn(
                      "flex items-center justify-between gap-3 rounded-xl border p-3.5",
                      enabled ? "border-[#E2E8F0] bg-[#FAFBFD]" : "border-[#F1F5F9] bg-[#F8FAFC] opacity-55",
                    )}
                  >
                    <div className="flex min-w-0 items-start gap-3">
                      <span
                        className={cn(
                          "mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border",
                          enabled ? m.activeClass : "border-[#E2E8F0] bg-white text-[#94A3B8]",
                        )}
                      >
                        <Icon className="h-4 w-4" />
                      </span>
                      <div className="min-w-0">
                        <p className="text-[13.5px] font-bold text-[#0F172A]">{m.name}</p>
                        <p className="text-[11.5px] text-[#64748B]">{locale === "en" ? m.desc.en : m.desc.id}</p>
                      </div>
                    </div>
                    <span
                      className={cn(
                        "shrink-0 rounded-full px-2.5 py-0.5 text-[11px] font-bold",
                        enabled ? "bg-[#ECFDF5] text-[#047857]" : "bg-[#F1F5F9] text-[#94A3B8]",
                      )}
                    >
                      {enabled ? t("Diizinkan", "Allowed") : t("Tidak diizinkan", "Not allowed")}
                    </span>
                  </div>
                );
              })}
            </div>

            {/* Phone: two-column tiles */}
            <div className="mt-3 grid grid-cols-2 gap-2 sm:hidden">
              {MODULE_INFO.map((m) => {
                const enabled = allowedModules.includes(m.code);
                const Icon = m.icon;
                return (
                  <div
                    key={m.code}
                    className={cn(
                      "flex items-center gap-2 rounded-xl border p-2.5",
                      enabled ? "border-[#E2E8F0] bg-[#FAFBFD]" : "border-[#F1F5F9] bg-[#F8FAFC] opacity-55",
                    )}
                  >
                    <span
                      className={cn(
                        "flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border",
                        enabled ? m.activeClass : "border-[#E2E8F0] bg-white text-[#94A3B8]",
                      )}
                    >
                      <Icon className="h-4 w-4" />
                    </span>
                    <div className="min-w-0">
                      <p className="truncate text-[12px] font-bold text-[#0F172A]">{m.name.replace("PROViO ", "")}</p>
                      <p className={cn("text-[10.5px] font-semibold", enabled ? "text-[#047857]" : "text-[#94A3B8]")}>
                        {enabled ? t("Diizinkan", "Allowed") : t("Tidak diizinkan", "Not allowed")}
                      </p>
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        </div>

        {/* Password */}
        <div className="lg:col-span-5">
          <ChangePasswordCard />
        </div>
      </div>

      <ProfitSoundSettingsCard />
    </div>
  );
}
