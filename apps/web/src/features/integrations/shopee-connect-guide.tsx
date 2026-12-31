"use client";

import { Check, ChevronDown, Copy, ExternalLink } from "lucide-react";
import { useState } from "react";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

/**
 * Step-by-step guide for connecting a Shopee shop to PROViO: Shopee Open Platform app → Partner ID & Key →
 * sign in to Shopee. Steps already done (keys saved) are ticked.
 */
export function ShopeeConnectGuide({
  origin,
  keysSaved,
  defaultOpen = false,
}: {
  origin: string;
  keysSaved: boolean;
  defaultOpen?: boolean;
}) {
  const { t } = useLocale();
  const [open, setOpen] = useState(defaultOpen);
  const [copied, setCopied] = useState(false);
  const domain = origin.replace(/^https?:\/\//, "");

  const steps: { title: string; body: React.ReactNode; done?: boolean }[] = [
    {
      title: t("Buat aplikasi di Shopee Open Platform", "Create an app on Shopee Open Platform"),
      body: (
        <>
          {t(
            "Masuk ke Shopee Open Platform dengan akun Shopee Anda, buka App Management, lalu buat aplikasi baru.",
            "Sign in to Shopee Open Platform with your Shopee account, open App Management, then create a new app.",
          )}{" "}
          <a
            href="https://open.shopee.com"
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-0.5 font-semibold text-[#EE4D2D] hover:underline"
          >
            open.shopee.com <ExternalLink className="h-3 w-3" />
          </a>
        </>
      ),
    },
    {
      title: t("Daftarkan domain PROViO", "Register the PROViO domain"),
      body: (
        <>
          <span>
            {t(
              "Di pengaturan aplikasi, isi Redirect URL Domain dengan domain PROViO berikut:",
              "In the app settings, set the Redirect URL Domain to this PROViO domain:",
            )}
          </span>
          {domain && (
            <span className="mt-1.5 flex items-center gap-1.5">
              <code className="rounded-md bg-[#F1F5F9] px-2 py-1 font-mono text-[11.5px] font-semibold text-[#0F172A]">{domain}</code>
              <button
                type="button"
                onClick={() => {
                  void navigator.clipboard?.writeText(domain).then(() => {
                    setCopied(true);
                    window.setTimeout(() => setCopied(false), 1500);
                  });
                }}
                className="inline-flex items-center gap-1 rounded-md border border-[#E2E8F0] bg-white px-1.5 py-1 text-[11px] font-semibold text-[#475569] hover:bg-[#F8FAFC]"
              >
                {copied ? <Check className="h-3 w-3 text-[#059669]" /> : <Copy className="h-3 w-3" />}
                {copied ? t("Tersalin", "Copied") : t("Salin", "Copy")}
              </button>
            </span>
          )}
        </>
      ),
    },
    {
      title: t("Salin Partner ID & Partner Key", "Copy the Partner ID & Partner Key"),
      body: t(
        "Setelah aplikasi dibuat, Shopee menampilkan Partner ID dan Partner Key. Gunakan yang Live untuk toko sungguhan, atau yang Test untuk uji coba.",
        "Once the app is created, Shopee shows its Partner ID and Partner Key. Use the Live ones for real shops, or the Test ones for trials.",
      ),
    },
    {
      title: t("Simpan di PROViO", "Save them in PROViO"),
      body: t(
        "Klik Hubungkan Akun Shopee → Atur Partner ID & Key, tempel keduanya, lalu klik Simpan. Cukup sekali untuk semua toko.",
        "Click Connect Shopee Account → Set Partner ID & Key, paste both, then click Save. Needed only once for all shops.",
      ),
      done: keysSaved,
    },
    {
      title: t("Login ke Shopee & beri izin", "Sign in to Shopee & allow access"),
      body: t(
        "Klik Hubungkan Akun Shopee → Login ke Shopee, pilih toko PROViO, lalu login dengan akun penjual Shopee dan klik Confirm Authorization.",
        "Click Connect Shopee Account → Sign in to Shopee, pick the PROViO store, then sign in with the Shopee seller account and click Confirm Authorization.",
      ),
    },
    {
      title: t("Selesai — toko terhubung", "Done — the shop is connected"),
      body: t(
        "Anda otomatis kembali ke halaman ini dan toko muncul di daftar akun. Klik Cek Koneksi Shopee untuk memastikan semuanya berjalan.",
        "You return to this page automatically and the shop appears in the account list. Click Check Shopee Connection to make sure everything works.",
      ),
    },
  ];

  return (
    <div className="overflow-hidden rounded-2xl border border-[#FFE1D6] bg-[#FFF8F5]">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-expanded={open}
        className="flex w-full items-center justify-between gap-3 px-4 py-3 text-left"
      >
        <span>
          <span className="block text-[13px] font-bold text-[#7C2D12]">
            {t("Panduan: cara menghubungkan akun Shopee", "Guide: how to connect a Shopee account")}
          </span>
          <span className="block text-[11.5px] text-[#9A3412]">
            {t("{n} langkah, sekitar 5 menit", "{n} steps, about 5 minutes", { n: steps.length })}
          </span>
        </span>
        <ChevronDown className={cn("h-4 w-4 shrink-0 text-[#C2410C] transition", open && "rotate-180")} />
      </button>
      {open && (
        <ol className="space-y-0 border-t border-[#FFE1D6] bg-white px-4 py-3">
          {steps.map((s, i) => (
            <li key={i} className="relative flex gap-3 pb-3.5 last:pb-0">
              {i < steps.length - 1 && <span className="absolute top-7 bottom-0 left-[13px] w-px bg-[#FED7C3]" aria-hidden />}
              <span
                className={cn(
                  "relative z-10 flex h-7 w-7 shrink-0 items-center justify-center rounded-full text-[12px] font-bold",
                  s.done ? "bg-[#059669] text-white" : "bg-[#EE4D2D] text-white",
                )}
              >
                {s.done ? <Check className="h-3.5 w-3.5" /> : i + 1}
              </span>
              <div className="min-w-0 pt-0.5">
                <p className="text-[12.5px] font-bold text-[#0F172A]">
                  {s.title}
                  {s.done && (
                    <span className="ml-1.5 rounded-full bg-[#ECFDF5] px-1.5 py-0.5 text-[10px] font-semibold text-[#047857]">
                      {t("Sudah", "Done")}
                    </span>
                  )}
                </p>
                <div className="mt-0.5 text-[12px] leading-relaxed text-[#475569]">{s.body}</div>
              </div>
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}
