import { ArrowLeft } from "lucide-react";
import type { Metadata } from "next";
import { PAGE_META } from "@/lib/seo/site";
import Link from "next/link";
import { AuthScene, ProvioBrandHeader } from "../_components/auth-scene";

export const metadata: Metadata = {
  title: PAGE_META.register.title,
  description: PAGE_META.register.description,
  alternates: { canonical: "/register" },
};

export default function RegisterPage() {
  return (
    <AuthScene label="Pendaftaran akun PROViO">
      <ProvioBrandHeader
        title="Buat akun PROViO"
        subtitle="Daftar dengan akun Google Anda dan langsung masuk ke workspace inventori, pembelian, dan analitik."
      />

      <a
        href="/api/v1/auth/google/start?next=%2Fdashboard"
        className="mt-6 inline-flex h-10 w-full items-center justify-center rounded-lg bg-[#007AFF] px-4 text-[14px] font-semibold text-white shadow-[0_1px_2px_rgba(0,0,0,0.1),inset_0_1px_0_rgba(255,255,255,0.18)] transition hover:bg-[#0070EB] active:bg-[#0062CC]"
      >
        Daftar & masuk dengan Google
      </a>

      <Link
        href="/login"
        className="mt-2 inline-flex h-10 w-full items-center justify-center gap-2 rounded-lg border border-black/[0.1] bg-white/80 px-4 text-[13.5px] font-medium text-[#1D1D1F] shadow-xs transition hover:bg-white"
      >
        <ArrowLeft className="h-4 w-4" aria-hidden="true" />
        <span>Kembali ke halaman masuk</span>
      </Link>
    </AuthScene>
  );
}
