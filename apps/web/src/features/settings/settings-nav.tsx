"use client";

import { KeyRound, Mail, ShieldCheck, Users } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useSession } from "@/lib/auth/session";
import { cn } from "@/lib/utils/format";

export function SettingsNav() {
  const pathname = usePathname();
  const me = useSession();
  const roleCode = (me.role_code || "").toUpperCase();
  const isOwnerOrMerchant =
    !!me.is_owner ||
    roleCode === "OWNER" ||
    roleCode === "MERCHANT" ||
    roleCode === "MERCHANT_OWNER" ||
    roleCode === "SELLER_OWNER";

  if (!isOwnerOrMerchant) {
    return null;
  }

  const tabs = [
    {
      href: "/settings",
      label: "Settings",
      subtitle: "Kebijakan approval, inventory pool & review triwulanan",
      icon: ShieldCheck,
      active: pathname === "/settings",
    },
    {
      href: "/settings/members",
      label: "Manajemen Member & Hak Akses",
      subtitle: "Undang via email, atur role, Store & fitur Inventory / Procure / Insight",
      icon: Users,
      active: pathname === "/settings/members" || pathname.startsWith("/settings/members/"),
    },
    {
      href: "/settings/reports",
      label: "Business Performance Summary",
      subtitle: "Laporan email harian, mingguan & bulanan",
      icon: Mail,
      active: pathname === "/settings/reports",
    },
    {
      href: "/profile",
      label: "Profil & Ubah Password",
      subtitle: "Informasi akun & keamanan kata sandi Anda",
      icon: KeyRound,
      active: pathname === "/profile",
    },
  ];

  return (
    <nav
      aria-label="Menu Pengaturan & Akses Seller"
      className="grid grid-cols-1 gap-2.5 rounded-2xl border border-[#E6ECF5] bg-white p-2 sm:grid-cols-2 xl:grid-cols-4"
    >
      {tabs.map((tab) => {
        const Icon = tab.icon;
        return (
          <Link
            key={tab.href}
            href={tab.href}
            aria-current={tab.active ? "page" : undefined}
            className={cn(
              "flex items-start gap-3 rounded-xl border px-3.5 py-2.5 transition",
              tab.active
                ? "border-[#BFDBFE] bg-[#EFF6FF] shadow-2xs"
                : "border-transparent bg-transparent hover:border-[#E2E8F0] hover:bg-[#F8FAFC]",
            )}
          >
            <span
              className={cn(
                "mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg",
                tab.active ? "bg-[#007AFF] text-white" : "bg-[#F1F5F9] text-[#475569]",
              )}
            >
              <Icon className="h-4 w-4" />
            </span>
            <span className="min-w-0 flex-1">
              <span
                className={cn(
                  "block truncate text-[13px] font-bold",
                  tab.active ? "text-[#007AFF]" : "text-[#0F172A]",
                )}
              >
                {tab.label}
              </span>
              <span className="block truncate text-[11px] text-[#64748B]">{tab.subtitle}</span>
            </span>
          </Link>
        );
      })}
    </nav>
  );
}
