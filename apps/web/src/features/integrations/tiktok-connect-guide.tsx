"use client";

import { Check, ChevronDown, Copy, ExternalLink } from "lucide-react";
import { useState } from "react";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

/**
 * Step-by-step guide for connecting a TikTok Shop (and Tokopedia, which connects through TikTok Shop):
 * Partner Center app → App Key & Secret → sign in to TikTok Shop. Steps already done are ticked.
 */
export function TiktokConnectGuide({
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
  const callback = origin ? `${origin}/api/v1/integrations/tiktok/callback` : "";

  const steps: { title: string; body: React.ReactNode; done?: boolean }[] = [
    {
      title: t("Buat aplikasi di TikTok Shop Partner Center", "Create an app in TikTok Shop Partner Center"),
      body: (
        <>
          {t(
            "Daftar atau masuk sebagai partner/developer, lalu buat aplikasi baru untuk toko Anda.",
            "Sign up or sign in as a partner/developer, then create a new app for your shop.",
          )}{" "}
          <a
            href="https://partner.tiktokshop.com"
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-0.5 font-semibold text-[#0F172A] underline-offset-2 hover:underline"
          >
            partner.tiktokshop.com <ExternalLink className="h-3 w-3" />
          </a>
        </>
      ),
    },
    {
      title: t("Daftarkan alamat kembali PROViO", "Register the PROViO return address"),
      body: (
        <>
          <span>
            {t(
              "Di pengaturan aplikasi, isi Redirect URL dengan alamat berikut:",
              "In the app settings, set the Redirect URL to this address:",
            )}
          </span>
          {callback && (
            <span className="mt-1.5 flex items-center gap-1.5">
              <code className="min-w-0 truncate rounded-md bg-[#F1F5F9] px-2 py-1 font-mono text-[11px] font-semibold text-[#0F172A]" title={callback}>
                {callback}
              </code>
              <button
                type="button"
                onClick={() => {
                  void navigator.clipboard?.writeText(callback).then(() => {
                    setCopied(true);
                    window.setTimeout(() => setCopied(false), 1500);
                  });
                }}
                className="inline-flex shrink-0 items-center gap-1 rounded-md border border-[#E2E8F0] bg-white px-1.5 py-1 text-[11px] font-semibold text-[#475569] hover:bg-[#F8FAFC]"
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
      title: t("Aktifkan izin & salin App Key / App Secret", "Enable permissions & copy the App Key / App Secret"),
      body: t(
        "Aktifkan izin untuk produk, stok, dan pesanan, lalu salin App Key dan App Secret aplikasi.",
        "Enable the product, inventory and order permissions, then copy the app's App Key and App Secret.",
      ),
    },
    {
      title: t("Simpan di PROViO", "Save them in PROViO"),
      body: t(
        "Klik Hubungkan TikTok Shop & Tokopedia → Atur App Key & Secret, tempel keduanya, lalu klik Simpan. Cukup sekali.",
        "Click Connect TikTok Shop & Tokopedia → Set App Key & Secret, paste both, then click Save. Needed only once.",
      ),
      done: keysSaved,
    },
    {
      title: t("Login ke TikTok Shop & beri izin", "Sign in to TikTok Shop & allow access"),
      body: t(
        "Klik Login ke TikTok Shop, pilih toko PROViO, lalu login dengan akun penjual dan setujui izinnya. Untuk Tokopedia, pakai akun TikTok Shop yang terhubung dengan toko Tokopedia Anda.",
        "Click Sign in to TikTok Shop, pick the PROViO store, then sign in with the seller account and approve access. For Tokopedia, use the TikTok Shop account linked to your Tokopedia shop.",
      ),
    },
    {
      title: t("Selesai — toko terhubung", "Done — the shop is connected"),
      body: t(
        "Anda otomatis kembali ke halaman ini dan toko muncul di daftar akun, siap untuk sinkronisasi produk, stok, dan pesanan.",
        "You return to this page automatically and the shop appears in the account list, ready to sync products, stock and orders.",
      ),
    },
  ];

  return (
    <div className="overflow-hidden rounded-2xl border border-[#E2E8F0] bg-[#F8FAFC]">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-expanded={open}
        className="flex w-full items-center justify-between gap-3 px-4 py-3 text-left"
      >
        <span>
          <span className="block text-[13px] font-bold text-[#0F172A]">
            {t("Panduan: cara menghubungkan TikTok Shop & Tokopedia", "Guide: how to connect TikTok Shop & Tokopedia")}
          </span>
          <span className="block text-[11.5px] text-[#64748B]">
            {t("{n} langkah, sekitar 5 menit", "{n} steps, about 5 minutes", { n: steps.length })}
          </span>
        </span>
        <ChevronDown className={cn("h-4 w-4 shrink-0 text-[#475569] transition", open && "rotate-180")} />
      </button>
      {open && (
        <ol className="border-t border-[#E2E8F0] bg-white px-4 py-3">
          {steps.map((s, i) => (
            <li key={i} className="relative flex gap-3 pb-3.5 last:pb-0">
              {i < steps.length - 1 && <span className="absolute top-7 bottom-0 left-[13px] w-px bg-[#E2E8F0]" aria-hidden />}
              <span
                className={cn(
                  "relative z-10 flex h-7 w-7 shrink-0 items-center justify-center rounded-full text-[12px] font-bold text-white",
                  s.done ? "bg-[#059669]" : "bg-[#0F172A]",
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
