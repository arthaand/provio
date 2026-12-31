"use client";

import { Check, ChevronDown, Copy, ExternalLink } from "lucide-react";
import { useState } from "react";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

/**
 * Step-by-step guide for connecting a Shopify store. Main path: a custom app in the store's Shopify admin and its
 * Admin API access token (shpat_…). Optional path: a Shopify Partner app with OAuth (Client ID & Secret).
 */
export function ShopifyConnectGuide({
  origin,
  oauthSaved,
  defaultOpen = false,
}: {
  origin: string;
  oauthSaved: boolean;
  defaultOpen?: boolean;
}) {
  const { t } = useLocale();
  const [open, setOpen] = useState(defaultOpen);
  const [copied, setCopied] = useState(false);
  const callback = origin ? `${origin}/api/v1/integrations/shopify/callback` : "";
  const scopes = "read_products, write_products, read_inventory, write_inventory, read_orders, read_locations";

  const steps: { title: string; body: React.ReactNode }[] = [
    {
      title: t("Buat aplikasi di Shopify Admin toko", "Create an app in the store's Shopify admin"),
      body: (
        <>
          {t(
            "Buka Settings → Apps and sales channels → Develop apps, lalu klik Create an app.",
            "Open Settings → Apps and sales channels → Develop apps, then click Create an app.",
          )}{" "}
          <a
            href="https://admin.shopify.com"
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-0.5 font-semibold text-[#5E8E3E] hover:underline"
          >
            admin.shopify.com <ExternalLink className="h-3 w-3" />
          </a>
        </>
      ),
    },
    {
      title: t("Pilih izin Admin API", "Choose the Admin API permissions"),
      body: (
        <>
          <span>{t("Di Configure Admin API scopes, centang:", "Under Configure Admin API scopes, tick:")}</span>
          <code className="mt-1 block rounded-md bg-[#F1F5F9] px-2 py-1 font-mono text-[11px] leading-relaxed text-[#0F172A]">{scopes}</code>
        </>
      ),
    },
    {
      title: t("Install aplikasi & salin token", "Install the app & copy the token"),
      body: t(
        "Klik Install app, lalu salin Admin API access token (diawali shpat_). Token hanya ditampilkan sekali, simpan baik-baik.",
        "Click Install app, then copy the Admin API access token (starts with shpat_). It is shown only once, so keep it safe.",
      ),
    },
    {
      title: t("Hubungkan di PROViO", "Connect it in PROViO"),
      body: t(
        "Klik Hubungkan Toko Shopify → Hubungkan toko, pilih toko PROViO, isi domain nama-toko.myshopify.com, tempel token, lalu simpan.",
        "Click Connect Shopify Store → Connect a store, pick the PROViO store, enter the store-name.myshopify.com domain, paste the token, then save.",
      ),
    },
    {
      title: t("Selesai — toko terhubung", "Done — the store is connected"),
      body: t(
        "Toko muncul di daftar akun, siap untuk sinkronisasi produk, stok per lokasi, dan pesanan.",
        "The store appears in the account list, ready to sync products, stock per location and orders.",
      ),
    },
  ];

  return (
    <div className="overflow-hidden rounded-2xl border border-[#D9E8CF] bg-[#F6FAF3]">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-expanded={open}
        className="flex w-full items-center justify-between gap-3 px-4 py-3 text-left"
      >
        <span>
          <span className="block text-[13px] font-bold text-[#2F4F1F]">
            {t("Panduan: cara menghubungkan toko Shopify", "Guide: how to connect a Shopify store")}
          </span>
          <span className="block text-[11.5px] text-[#4E7A32]">
            {t("{n} langkah, sekitar 5 menit", "{n} steps, about 5 minutes", { n: steps.length })}
          </span>
        </span>
        <ChevronDown className={cn("h-4 w-4 shrink-0 text-[#4E7A32] transition", open && "rotate-180")} />
      </button>
      {open && (
        <div className="border-t border-[#D9E8CF] bg-white px-4 py-3">
          <ol>
            {steps.map((s, i) => (
              <li key={i} className="relative flex gap-3 pb-3.5 last:pb-0">
                {i < steps.length - 1 && <span className="absolute top-7 bottom-0 left-[13px] w-px bg-[#D9E8CF]" aria-hidden />}
                <span className="relative z-10 flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-[#5E8E3E] text-[12px] font-bold text-white">
                  {i + 1}
                </span>
                <div className="min-w-0 pt-0.5">
                  <p className="text-[12.5px] font-bold text-[#0F172A]">{s.title}</p>
                  <div className="mt-0.5 text-[12px] leading-relaxed text-[#475569]">{s.body}</div>
                </div>
              </li>
            ))}
          </ol>

          <div className="mt-3 rounded-xl border border-dashed border-[#CBD5E1] bg-[#F8FAFC] p-3 text-[12px] leading-relaxed text-[#475569]">
            <p className="flex items-center gap-1.5 font-bold text-[#0F172A]">
              {t("Opsional: login lewat aplikasi Shopify (OAuth)", "Optional: sign in through a Shopify app (OAuth)")}
              {oauthSaved && (
                <span className="rounded-full bg-[#ECFDF5] px-1.5 py-0.5 text-[10px] font-semibold text-[#047857]">
                  {t("Sudah diatur", "Already set")}
                </span>
              )}
            </p>
            <p className="mt-0.5">
              {t(
                "Untuk banyak toko, buat aplikasi di Shopify Partners, isi Allowed redirection URL dengan alamat di bawah, lalu simpan Client ID & Secret lewat Atur Client ID & Secret.",
                "For many stores, create an app in Shopify Partners, set its Allowed redirection URL to the address below, then save the Client ID & Secret via Set Client ID & Secret.",
              )}
            </p>
            {callback && (
              <span className="mt-1.5 flex items-center gap-1.5">
                <code className="min-w-0 truncate rounded-md bg-white px-2 py-1 font-mono text-[11px] font-semibold text-[#0F172A]" title={callback}>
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
          </div>
        </div>
      )}
    </div>
  );
}
